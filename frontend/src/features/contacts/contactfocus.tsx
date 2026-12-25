// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { components } from "../../api/schema";
import { useAssignOnPage } from "../../components/assigncolleague";
import { ClaimRefused, claimStep } from "../../components/claimstep";
import {
  useJustInStep,
  useLatestInboundRead,
} from "../../components/latestinbound";
import {
  FocusCard,
  type FocusStep,
  withDoors,
} from "../../design-system/focuscard";
import { useRecordTimeline } from "../../design-system/recordtimeline";
import { StandingCitations } from "../../design-system/standingcitations";
import { useLocale, useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { useClaimRecord } from "../../lib/claimrecord";
import { useCompanyZone } from "../../lib/companyzone";
import type { ContactTab } from "../../lib/contacttab";
import { useSourceOpener } from "../../lib/opensource";
import { routeHash } from "../../lib/router";
import { saidEvidence } from "../../lib/standinglatest";
import { withStandingLine } from "../../lib/standingline";
import { useViewerZone } from "../../lib/viewerzone";
import { contactFocusSignals, contactFocusStatus } from "./contactfocusmap";
import { ContactMeasures, ContactTimeline } from "./contacthowitstands";
import { contactVerdict } from "./contactstanding";
import { useContactNext } from "./contacttoday";

type Contact360 = components["schemas"]["Contact360"];
type ContactMomentAction = components["schemas"]["ContactMomentAction"];

/**
 * The contact's Focus card on its Overview. The status is the moment the
 * server's ladder picked, else the strength band. The step is that moment's
 * move, else the most urgent task, else what just came in. The evidence is the
 * newest thing said on the record. The band and readings open from the status
 * line, and the contact's time runs across the card's foot.
 */
export function ContactFocusCard({
  view,
  onAction,
  onOpenTab,
  onOpenTasks,
  onOpenEmail,
  onAddTask,
  draft,
  statement,
}: Readonly<{
  view: Contact360;
  onAction: (action: ContactMomentAction) => void;
  // The page's own tab move, which keeps the reader's way back.
  onOpenTab: (tab: ContactTab) => void;
  onOpenTasks?: () => void;
  onOpenEmail?: (activityId: string) => void;
  // Opens the task form on this contact; absent where the reader may not log.
  onAddTask?: () => void;
  draft?: FocusStep;
  // Why this reader takes no verb on the contact, in place of every verb.
  statement?: string;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const companyZone = useCompanyZone();
  const words = { t, locale, zone, companyZone };
  // The 360's page seeds the line; a wider zoom pages older rows from the list.
  const history = useRecordTimeline("contact", view.contact.id, {
    firstPage: view.activities,
    enabled: Boolean(view.activities),
  });
  const next = useContactNext({
    view,
    onAction,
    onOpenTasks,
    onOpenEmail,
    onAddTask,
  });
  const inbound = useJustInStep(next.about);
  const unanswered =
    useLatestInboundRead("contact", view.contact.id).data?.data.length ?? 0;
  const { verdict, line, focus } = useContactStanding(view, history.activities);
  const openHistory = () => onOpenTab("timeline");
  const claim = useContactClaim(view.contact, statement !== undefined);
  const own = [...next.steps, inbound, draft].filter(
    (step): step is FocusStep => step !== undefined,
  );
  const card = (
    <FocusCard
      status={focus.status}
      modelSources={
        line.sources?.by === "model" ? line.sources.count : undefined
      }
      receipts={
        line.citations && <StandingCitations citations={line.citations} />
      }
      receiptIds={line.citations?.map((citation) => citation.id)}
      steps={claim.step ? [claim.step] : own}
      statement={claim.step ? undefined : statement}
      empty={next.empty}
      add={statement ? undefined : next.add}
      more={next.more}
      evidence={saidEvidence(history.activities, view, words, openHistory)}
      signals={withDoors(contactFocusSignals(view, words, unanswered), {
        lastFrom: { onOpen: openHistory },
        owe: { onOpen: openHistory },
        deal: dealDoor(view, onOpenTab),
        meeting: { onOpen: () => onOpenTab("meetings") },
      })}
      driving={focus.driving}
      measures={
        <ContactMeasures view={view} verdict={verdict} onOpenTab={onOpenTab} />
      }
      timeline={
        <ContactTimeline
          view={view}
          history={history}
          gapTone={focus.driving === "lastFrom" ? focus.status.tone : undefined}
          onOpenTab={onOpenTab}
        />
      }
    />
  );
  return (
    <>
      {claim.beside}
      {card}
    </>
  );
}

// A contact nobody owns is read-only to most readers, and claiming is their way
// in, so the claim stands where the refusal would. A reader who may change it
// already keeps the contact's own steps.
function useContactClaim(contact: Contact360["contact"], readOnly: boolean) {
  const t = useT();
  const mayWrite = useCanWrite("contact", "update");
  const queryClient = useQueryClient();
  const claim = useMutation({
    mutationKey: ["contact-claim", contact.id],
    mutationFn: useClaimRecord("contact", contact.id),
    // Most often a colleague was faster, so the page shows who holds it now.
    onError: () =>
      queryClient.invalidateQueries({ queryKey: ["contact360", contact.id] }),
  });
  const assign = useAssignOnPage("contact", contact);
  const claimable =
    readOnly && mayWrite && !contact.archived_at && !contact.owner_id;
  return {
    step: claimable
      ? claimStep("contact", contact.version, claim, assign.ask, t)
      : undefined,
    beside: (
      <>
        <ClaimRefused kind="contact" ownerId={contact.owner_id} claim={claim} />
        {assign.list}
      </>
    ),
  };
}

// The open deal the tile names is one record, so it links to that deal's page;
// with none named, the tile opens the Deals tab.
function dealDoor(view: Contact360, onOpenTab: (tab: ContactTab) => void) {
  const deal = view.commercial?.related_deals[0]?.deal;
  return deal
    ? { href: routeHash({ screen: "deals", id: deal.deal_id }) }
    : { onOpen: () => onOpenTab("deals") };
}

// The contact's call, as the status line and its Breakdown read it. It is the
// moment's word, else the band. A model's line, where one was written, takes
// the reason's place.
function useContactStanding(
  view: Contact360,
  rows: Parameters<typeof saidEvidence>[0],
) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const openSource = useSourceOpener();
  const read = contactVerdict(view, t);
  const line = withStandingLine(
    read ?? { sentence: undefined },
    view.standing_line,
    { rows, t, locale, zone, open: openSource },
  );
  const verdict = read ? { ...read, sentence: line.verdict.sentence } : null;
  const focus = contactFocusStatus(view, verdict, t("record.notShown"));
  return {
    verdict,
    line,
    // A model's line says more than the count it stands in for.
    focus: line.sources
      ? { ...focus, status: { ...focus.status, repeated: false, typed: false } }
      : focus,
  };
}
