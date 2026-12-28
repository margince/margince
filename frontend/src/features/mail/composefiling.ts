// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { useRoster } from "../../components/entityref";
import {
  liveProjects,
  type PickableProject,
  useSoleProjectDefault,
} from "../../design-system/projectpicker";
import { useThreadProject } from "../../lib/activityfiling";
import { addressKey } from "../../lib/addresskey";
import { relatedContactsQuery } from "../../lib/contact.queries";
import { useHealthScope } from "../../lib/healthscope";
import { unwrap } from "../../lib/problem";
import { useMe } from "../../lib/session";
import { useCompany360 } from "../companies/company360";
import { useContact360 } from "../contacts/contact360";
import { useProjectRecord } from "../projects/projectrecord";
import { deadRecipientsAmong } from "./composereachability";
import { useRecipientSuggestions } from "./composerecipients";
import type { RelinkKind } from "./composerelink";
import { stripSubjectTag, subjectTag, withSubjectTag } from "./subjecttag";

// A project record as the one row its own picker offers. `liveProjects` still
// filters it, so a closed project gets no picker. Nothing is offered while the
// read is out.
function projectItself(
  project: components["schemas"]["Project"] | null,
): PickableProject[] {
  if (!project) {
    return [];
  }
  return [
    {
      project_id: project.id,
      name: project.name,
      key: project.key,
      phase: project.phase,
    },
  ];
}

// The project and company the anchor record names. A deal carries both as
// columns; a project names itself and a company is its own account.
export function useAnchorProject(
  entityType: RelinkKind,
  entityId: string,
): {
  projectId?: string | null;
  companyId?: string;
  dealOpen: boolean;
  settled: boolean;
} {
  const query = useQuery({
    // The deal page's own key, so the composer costs no request there and
    // cannot disagree with the page behind it.
    queryKey: ["deal", entityId],
    queryFn: async ({ signal }) => {
      return unwrap(
        await api.GET("/deals/{id}", {
          signal,
          params: { path: { id: entityId } },
        }),
      );
    },
    enabled: entityType === "deal" && entityId !== "",
    staleTime: 60_000,
  });
  return {
    projectId: entityType === "project" ? entityId : query.data?.project_id,
    companyId:
      entityType === "deal"
        ? (query.data?.company_id ?? undefined)
        : entityType === "company"
          ? entityId
          : undefined,
    dealOpen: query.data?.status === "open",
    // A failed read says nothing about the deal's project. Unsettled keeps
    // the composer quiet rather than dropping the filing.
    settled: entityType !== "deal" || (!query.isPending && !query.isError),
  };
}

/**
 * Which project this message files under, and the subject tag that follows it.
 *
 * The rep chooses and the composer suggests. A thread filed on the deal the
 * rep writes from keeps its own project. A thread filed elsewhere can belong
 * to another deal of the same customer, so the deal's own project wins over
 * it. A suggestion is adopted once, so a rep who picks None is not overruled
 * later.
 *
 * The tag stays in the subject while a project is chosen and the switch is on.
 * It returns whenever a draft or a retype replaces the subject. The switch
 * turned off keeps it out the same way; picking None removes it.
 */
// The rep's switch, or a restored subject. `under` is the project it came back
// under, pinned once the rep picks another.
type TagChoice = boolean | { saved: string; under?: string };

/**
 * Whether the project's key goes in the subject. Off holds for one message and
 * is never stored, because the tag files the client's answer.
 *
 * A restored subject is read against the key of the project it came back
 * under, so a foreign key stays the rep's text. A pick keeps that answer.
 */
function useTagSwitch({
  filingKey,
  projectId,
  settled,
  open,
}: Readonly<{
  filingKey: string;
  projectId: string;
  /** Whether the project the message files under is decided. */
  settled: boolean;
  open: boolean;
}>) {
  const [choices, setChoices] = useState<Record<string, TagChoice>>({});
  const choice = choices[filingKey];
  const restored = typeof choice === "object" ? choice : undefined;
  const restoredUnder = restored ? (restored.under ?? projectId) : "";
  // The same query the filing reads while the project has not moved.
  const restoredRecord = useProjectRecord(restoredUnder || undefined, open);
  const restoredTag = subjectTag(restoredRecord.project);
  const readable = settled && (restoredUnder === "" || restoredRecord.settled);
  const restoredAnswer =
    restored !== undefined &&
    readable &&
    (restoredTag === "" || restored.saved.startsWith(restoredTag));
  // Stable, because the composer's restore callback lists it as a dependency.
  const choose = useCallback(
    (next: TagChoice) => {
      setChoices((current) => ({ ...current, [filingKey]: next }));
    },
    [filingKey],
  );
  const setTagged = useCallback((next: boolean) => choose(next), [choose]);
  const adoptSavedSubject = useCallback(
    (saved: string) => choose({ saved }),
    [choose],
  );
  return {
    tagged: restored ? restoredAnswer : choice !== false,
    // Left as it stands until the restored project's key is known.
    awaiting: restored !== undefined && !readable,
    // The key a restored subject still carries, for the filing to replace.
    carried: restoredAnswer ? restoredTag : undefined,
    setTagged,
    adoptSavedSubject,
    pinRestored: () => {
      if (restored && restored.under === undefined) {
        choose({ ...restored, under: projectId });
      }
    },
  };
}

function suggestedProject(
  thread: ReturnType<typeof useThreadProject>,
  anchor: Readonly<{ anchorDealId?: string; anchorProjectId?: string | null }>,
): string {
  const onAnchor = (thread.activity?.links ?? []).some(
    (link) =>
      link.entity_type === "deal" && link.entity_id === anchor.anchorDealId,
  );
  return onAnchor
    ? (thread.projectId ?? anchor.anchorProjectId ?? "")
    : (anchor.anchorProjectId ?? thread.projectId ?? "");
}

function useProjectFiling(input: {
  activityId?: string;
  initialProjectId?: string;
  /** The deal the message is written from, when it is one. */
  anchorDealId?: string;
  anchorProjectId?: string | null;
  anchorSettled: boolean;
  projects: readonly PickableProject[];
  subject: string;
  setSubject: (next: string) => void;
  /** Whether the composer is showing; a shut one reads nothing. */
  open: boolean;
}) {
  const thread = useThreadProject(input.activityId, input.open);
  // An empty string is a real answer ("None"), so unanswered is undefined.
  const filingKey = input.activityId ?? "";
  const [picks, setPicks] = useState<Record<string, string>>(() =>
    input.initialProjectId === undefined
      ? {}
      : { [filingKey]: input.initialProjectId },
  );
  const picked = picks[filingKey];
  const setPicked = useCallback(
    (next: string) => {
      setPicks((current) => ({ ...current, [filingKey]: next }));
    },
    [filingKey],
  );
  const settled = thread.settled && input.anchorSettled;
  const suggested = settled ? suggestedProject(thread, input) : "";
  // Each message owns its filing choice, including an explicit No project.
  if (suggested && picked === undefined) setPicked(suggested);
  const chosen = picked ?? suggested;
  // The account path has nothing to suggest from, so a company with one live
  // project defaults to it. The two rules never fire together.
  const defaultProject = useCallback(
    (next: string) => {
      if (picked === undefined) setPicked(next);
    },
    [picked, setPicked],
  );
  useSoleProjectDefault(input.projects, chosen, defaultProject, filingKey);
  // A value the option list lacks shows as no choice. Writing that back would
  // race the adoption above, so it is only read.
  const offered =
    chosen === "" ||
    input.projects.some((project) => project.project_id === chosen);
  const projectId = offered ? chosen : "";
  const { project } = useProjectRecord(projectId || undefined, input.open);
  const ownTag = subjectTag(project);
  const switchState = useTagSwitch({
    filingKey,
    projectId,
    settled,
    open: input.open,
  });
  const { tagged, setTagged, adoptSavedSubject, pinRestored } = switchState;
  const chooseProject = (next: string) => {
    pinRestored();
    setPicked(next);
  };
  const { awaiting, carried } = switchState;
  const tag = tagged ? ownTag : "";
  const subject = input.subject;
  const setSubject = input.setSubject;
  const open = input.open;
  const previousTag = useRef("");
  // A restored key is the one in the subject once, when the restore is read.
  // After that the key last applied is what a change strips.
  const seededFrom = useRef<string | undefined>(undefined);
  useEffect(() => {
    // A shut composer reads no project, so this rule would strip the tag off
    // a draft nobody is looking at.
    if (!open || awaiting) return;
    const restoreSeed = carried && `${filingKey} ${carried}`;
    if (restoreSeed && seededFrom.current !== restoreSeed) {
      seededFrom.current = restoreSeed;
      previousTag.current = carried;
    }
    const priorTag = previousTag.current;
    previousTag.current = tag;
    const withoutOld = priorTag ? stripSubjectTag(subject, priorTag) : subject;
    const wanted = tag
      ? withSubjectTag(withoutOld, tag)
      : stripSubjectTag(withoutOld, ownTag);
    if (wanted !== subject) {
      setSubject(wanted);
    }
  }, [open, awaiting, carried, filingKey, tag, ownTag, subject, setSubject]);
  return {
    draftProjectId: chosen,
    projectId,
    setProjectId: chooseProject,
    /** Empty when the chosen project has no tag to offer. */
    ownTag,
    tagged,
    setTagged,
    adoptSavedSubject,
  };
}

/**
 * The contact an address belongs to, read off the two 360s the composer already
 * holds. Addresses compare case-blind, the way a mailbox does. An address
 * neither names is no contact the composer can record anything on. Of two
 * contacts on one address, the first the sender may attach to wins.
 */
export function contactsByAddress(
  contact: ReturnType<typeof useContact360>["data"],
  company: ReturnType<typeof useCompany360>["data"],
): (address: string) => string | undefined {
  const owners = new Map<string, { id: string; attachable: boolean }>();
  const own = (
    address: string | null | undefined,
    owner: { id: string; attachable: boolean },
  ) => {
    const key = address ? addressKey(address) : undefined;
    const held = key ? owners.get(key) : undefined;
    if (key && (!held || (owner.attachable && !held.attachable))) {
      owners.set(key, owner);
    }
  };
  const subject = contact?.contact;
  for (const address of subject?.emails ?? []) {
    if (subject) {
      own(address.email, {
        id: subject.id,
        attachable: subject.attachable === true,
      });
    }
  }
  for (const member of company?.contacts?.data ?? []) {
    own(member.primary_email, {
      id: member.contact_id,
      attachable: member.attachable,
    });
  }
  return (address) => owners.get(addressKey(address))?.id;
}

/**
 * The account contact the draft is for (first in To), and those the send links.
 * Bcc is left out: its link would show every reader whom the mail hid.
 */
export function useAccountRecipient(
  companyId: string | undefined,
  addressed: Readonly<{
    to: readonly string[];
    cc: readonly string[];
  }>,
  // The contact a verb on the account started from, offered into an empty To
  // unless the caller holds the record's own address.
  started: Readonly<{ contactId?: string; recordAddress?: string }>,
) {
  const company = useCompany360(companyId ?? "");
  const contacts = company.data?.contacts?.data ?? [];
  const ownerOf = contactsByAddress(undefined, company.data);
  const recipientId =
    addressed.to.map(ownerOf).find((owner) => owner !== undefined) ?? "";
  const attachable = new Set(
    contacts
      .filter((contact) => contact.attachable)
      .map((contact) => contact.contact_id),
  );
  const contactIds = [
    ...new Set(
      [...addressed.to, ...addressed.cc]
        .map(ownerOf)
        // One the sender may not attach to would refuse the whole send.
        .filter(
          (owner): owner is string =>
            owner !== undefined && attachable.has(owner),
        ),
    ),
  ];
  const startedFrom = contacts.find(
    (contact) => contact.contact_id === started.contactId,
  );
  const offeredAddress =
    started.recordAddress ?? startedFrom?.primary_email ?? undefined;
  // The started contact's address may still be on its way off the account.
  const offerPending =
    started.recordAddress === undefined &&
    started.contactId !== undefined &&
    company.isLoading;
  return {
    recipientId,
    contactIds,
    offeredAddress,
    // No address is offered into To, and none is still being read.
    nothingOffered: !offeredAddress && !offerPending,
    // An account with no contact leaves the draft nobody to write for.
    noContacts: company.isSuccess && contacts.length === 0,
  };
}

// Which projects a message may file under, per record kind: a contact's own,
// a project itself, and otherwise the account's.
function reachableFrom(
  entityType: RelinkKind,
  reads: Readonly<{
    contact: ReturnType<typeof useContact360>;
    ownProject: ReturnType<typeof useProjectRecord>;
    anchorCompany: ReturnType<typeof useCompany360>;
  }>,
): PickableProject[] {
  if (entityType === "contact") {
    return liveProjects(reads.contact.data?.projects);
  }
  if (entityType === "project") {
    return liveProjects(projectItself(reads.ownProject.project));
  }
  return liveProjects(reads.anchorCompany.data?.projects);
}

// The records around the message: its contact, its account, the projects it
// may file under, and the addresses the fields offer.
export function useComposeRecords({
  open,
  isChannelReply,
  entityType,
  entityId,
  recipientId,
  answering,
  subject,
  setSubject,
  addressed,
  initialProjectId,
}: Readonly<{
  open: boolean;
  isChannelReply: boolean;
  entityType: RelinkKind;
  entityId: string;
  /** The contact an account draft picked; it outranks the page's record. */
  recipientId: string;
  answering: string | undefined;
  subject: string;
  setSubject: (next: string) => void;
  /** Everybody on the message: To, Cc and Bcc; a new list only when one changes. */
  addressed: readonly string[];
  initialProjectId?: string;
}>) {
  // A channel reply's recipient is resolved on the server, so it asks nothing.
  const recipientContact = isChannelReply
    ? undefined
    : ((recipientId || undefined) ??
      (entityType === "contact" ? entityId : undefined));
  const contact = useContact360(
    recipientContact ?? "",
    open && recipientContact != null,
  );
  // Suggestions only, like the roster: the To field still takes any address.
  const readerScope = useHealthScope();
  const related = useQuery({
    ...relatedContactsQuery(recipientContact, readerScope ?? ""),
    enabled: open && recipientContact != null && readerScope !== undefined,
  });
  // roster-failure: suggestions only; the To field still takes any address.
  const mailing = open && !isChannelReply;
  const colleagues = useRoster("user", mailing);
  const senderAddress = useMe(mailing).data?.user.email;
  const anchorProject = useAnchorProject(entityType, entityId);
  // A project page's message is about that project, read as a record so the
  // picker names it the way the page does.
  const ownProject = useProjectRecord(
    entityType === "project" ? entityId : undefined,
    open,
  );
  // The account around the message, under the account page's own key. Its 360
  // includes the projects the company works as a partner or subcontractor.
  const anchorCompany = useCompany360(
    (entityType === "project"
      ? ownProject.project?.company_id
      : anchorProject.companyId) ?? "",
  );
  const reachableProjects = reachableFrom(entityType, {
    contact,
    ownProject,
    anchorCompany,
  });
  const projectFiling = useProjectFiling({
    initialProjectId,
    activityId: answering,
    anchorDealId: entityType === "deal" ? entityId : undefined,
    anchorProjectId: anchorProject.projectId,
    anchorSettled: anchorProject.settled,
    projects: reachableProjects,
    subject,
    setSubject,
    open,
  });
  // Held across renders, so the address fields skip the body's keystrokes.
  const deadRecipients = useMemo(
    () => deadRecipientsAmong(contact.data, [...addressed]),
    [contact.data, addressed],
  );
  const recipients = useRecipientSuggestions({
    contact: contact.data,
    related: related.data,
    company: anchorCompany.data,
    colleagues: colleagues.data,
    senderAddress,
  });
  return {
    // Whose conversations the rail lists, where the page's own read says.
    recordName:
      entityType === "contact"
        ? contact.data?.contact?.full_name
        : anchorCompany.data?.company?.display_name,
    reachableProjects,
    projectFiling,
    // Addresses known not to arrive, warned under the fields.
    deadRecipients,
    recipients,
  };
}

export type ComposeRecords = ReturnType<typeof useComposeRecords>;
