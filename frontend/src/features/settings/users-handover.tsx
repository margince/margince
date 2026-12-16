// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { useRecordOwnerOptions } from "../../components/assigneepicker";
import { useRosterHint, useRosterPartial } from "../../components/entityref";
import { AppLink } from "../../design-system/applink";
import { Field } from "../../design-system/atoms";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { ErrorLine } from "../../design-system/errorline";
import { Select } from "../../design-system/select";
import { useToast } from "../../design-system/toast";
import { formatNumber } from "../../format/format";
import { listFormat } from "../../format/formatters";
import { useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { labelFor, valueFor } from "../../lib/labelfor";
import { problemMessageOf, unwrap } from "../../lib/problem";
import type { User } from "./users-members";

// Deactivating a member moves none of the records they own, so their work is
// handed to a colleague here: before they leave, or afterwards.

type HandoverCounts = components["schemas"]["HandoverCounts"];
type HandoverResult = components["schemas"]["UserHandoverResult"];
type Stayed = components["schemas"]["UserHandoverStayed"];

const KIND_ROUTE: Record<Stayed["record_type"], string> = {
  lead: "leads",
  contact: "contacts",
  company: "companies",
  deal: "deals",
  project: "projects",
};

const KIND_LABEL: Record<Stayed["record_type"], MessageKey> = {
  lead: "users.handover.kind.lead",
  contact: "users.handover.kind.contact",
  company: "users.handover.kind.company",
  deal: "users.handover.kind.deal",
  project: "users.handover.kind.project",
};

const REASON_LABEL: Record<Stayed["reason"], MessageKey> = {
  receiver_cannot_edit: "users.handover.reason.receiver_cannot_edit",
  caller_cannot_edit: "users.handover.reason.caller_cannot_edit",
  role_unavailable: "users.handover.reason.role_unavailable",
  other: "users.handover.reason.other",
};

/** One record that stayed: its name as a link, what stayed, and the true reason. */
function StayedLine({
  entry,
  member,
  receiver,
}: Readonly<{ entry: Stayed; member: string; receiver: string }>) {
  const t = useT();
  const kind = t(labelFor(KIND_LABEL, entry.record_type));
  const what = entry.stayed
    ? t("users.handover.stayedRole", { role: entry.stayed, name: member })
    : t("users.handover.stayedOwner", { name: member });
  const why =
    entry.reason === "other" && entry.message
      ? entry.message
      : t(labelFor(REASON_LABEL, entry.reason), {
          kind,
          receiver,
          role: entry.stayed ?? "",
        });
  const route = valueFor(KIND_ROUTE, entry.record_type, undefined);
  return (
    <li>
      {route ? (
        <AppLink href={`#/${route}/${entry.record_id}`}>{entry.name}</AppLink>
      ) : (
        entry.name
      )}
      {": "}
      {what} {why}
    </li>
  );
}

/** The records a handover could not move, so the admin sees which and what to do. */
function StayedList({
  result,
  member,
  receiver,
}: Readonly<{ result: HandoverResult; member: string; receiver: string }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  return (
    <div role="alert">
      {result.left_records.length > 0 ? (
        <p>{t("users.handover.stayedTitle", { name: member })}</p>
      ) : (
        <p>
          {plural("users.handover.stayedUnseen", result.left_records_more, {
            count: formatNumber(result.left_records_more, locale),
            name: member,
          })}
        </p>
      )}
      <ul>
        {result.left_records.map((entry) => (
          <StayedLine
            key={`${entry.record_type}:${entry.record_id}:${entry.stayed ?? ""}`}
            entry={entry}
            member={member}
            receiver={receiver}
          />
        ))}
      </ul>
      {result.left_records.length > 0 && result.left_records_more > 0 && (
        <p>
          {plural("users.handover.stayedMore", result.left_records_more, {
            count: formatNumber(result.left_records_more, locale),
          })}
        </p>
      )}
    </div>
  );
}

const COUNTED = [
  ["deal", "users.handover.deals"],
  ["lead", "users.handover.leads"],
  ["contact", "users.handover.contacts"],
  ["company", "users.handover.companies"],
  ["project", "users.handover.projects"],
  ["task", "users.handover.tasks"],
  ["webhook", "users.handover.webhooks"],
  ["list", "users.handover.lists"],
  ["sdr_handoff", "users.handover.handoffs"],
  ["record_assignment", "users.handover.responsibilities"],
  ["mail_draft", "users.handover.drafts"],
] as const;

/** The records in a count as one phrase ("16 deals and 4 leads"); "" for none. */
function useRecordsPhrase() {
  const plural = usePlural();
  const { locale } = useLocale();
  return (counts: HandoverCounts) => {
    const parts = COUNTED.filter(([kind]) => counts[kind] > 0).map(
      ([kind, base]) =>
        plural(base, counts[kind], {
          count: formatNumber(counts[kind], locale),
        }),
    );
    return listFormat(locale, {
      style: "long",
      type: "conjunction",
    }).format(parts);
  };
}

function useMemberHandover(memberId: string, enabled: boolean) {
  return useQuery({
    queryKey: ["users", memberId, "handover"],
    enabled,
    queryFn: async () =>
      unwrap(
        await api.GET("/users/{id}/handover", {
          params: { path: { id: memberId } },
        }),
      ).owned,
  });
}

/** The held conversations a handover lets the receiver read, as a count only. */
function useHeldMailLine(member: User) {
  const plural = usePlural();
  const { locale } = useLocale();
  return (counts: HandoverCounts) =>
    counts.held_mail > 0
      ? plural("users.handover.heldMail", counts.held_mail, {
          count: formatNumber(counts.held_mail, locale),
          name: member.display_name,
        })
      : "";
}

/** What the member still owns, said where they are about to be deactivated. */
export function HandoverSummary({
  member,
  enabled,
}: Readonly<{ member: User; enabled: boolean }>) {
  const t = useT();
  const phrase = useRecordsPhrase();
  const heldMail = useHeldMailLine(member);
  const owned = useMemberHandover(member.id, enabled);
  if (owned.isError) {
    return <ErrorLine error={owned.error} />;
  }
  const records = owned.data ? phrase(owned.data) : "";
  const held = owned.data ? heldMail(owned.data) : "";
  if (!records && !held) {
    return null;
  }
  return (
    <>
      {records && (
        <p>
          {t("users.handover.owns", { name: member.display_name, records })}{" "}
          {t("users.handover.deactivateNote")}
        </p>
      )}
      {held && <p>{held}</p>}
    </>
  );
}

/** Hand every live record the member owns to one colleague. */
export function HandoverModal({
  member,
  open,
  onClose,
  returnFocusTo,
}: Readonly<{
  member: User;
  open: boolean;
  onClose: () => void;
  returnFocusTo: () => HTMLElement | null;
}>) {
  const t = useT();
  const toast = useToast();
  const queryClient = useQueryClient();
  const phrase = useRecordsPhrase();
  const heldMail = useHeldMailLine(member);
  const plural = usePlural();
  const { locale } = useLocale();
  const [receiver, setReceiver] = useState("");
  // One key per opening, so a retried Hand over replays the first answer.
  const [idempotencyKey, setIdempotencyKey] = useState(() =>
    crypto.randomUUID(),
  );
  const [stayed, setStayed] = useState<HandoverResult | null>(null);
  const owned = useMemberHandover(member.id, open);
  const owners = useRecordOwnerOptions(open);
  const options = owners.options.filter((option) => option.value !== member.id);
  // A roster that failed or stopped short is said so: a picker missing
  // colleagues looks just like a team without them.
  const rosterHint = useRosterHint(
    owners.roster,
    useRosterPartial("user", open),
  );
  const receiverName =
    options.find((option) => option.value === receiver)?.label ?? receiver;

  const handOver = useMutation({
    mutationFn: async (to: string) =>
      unwrap(
        await api.POST("/users/{id}/handover", {
          params: {
            path: { id: member.id },
            header: { "Idempotency-Key": idempotencyKey },
          },
          body: { to_user_id: to },
        }),
      ),
    onSuccess: async (result) => {
      // Records of every kind changed owner, so every list and page reads anew.
      await queryClient.invalidateQueries();
      if (result.left_records.length > 0 || result.left_records_more > 0) {
        // The dialog stays open on the records that stayed; a second try is a
        // new request, so it needs a new key.
        setStayed(result);
        setIdempotencyKey(crypto.randomUUID());
        return;
      }
      onClose();
      // One message each way: a second toast would replace the first unread.
      const discarded =
        result.mail_draft_discarded > 0
          ? ` ${plural("users.handover.draftsDiscarded", result.mail_draft_discarded, { count: formatNumber(result.mail_draft_discarded, locale), name: receiverName })}`
          : "";
      const left = phrase(result.left);
      if (left) {
        toast.show(
          `${t("users.handover.left", { name: member.display_name, records: left })}${discarded}`,
          { tone: "danger", sticky: true },
        );
        return;
      }
      const moved = phrase(result.moved);
      toast.show(
        `${
          moved
            ? t("users.handover.done", { records: moved, name: receiverName })
            : t("users.handover.nothingMoved")
        }${discarded}`,
      );
    },
  });

  const records = owned.data ? phrase(owned.data) : "";
  const held = owned.data ? heldMail(owned.data) : "";
  return (
    <ConfirmModal
      open={open}
      onClose={onClose}
      title={t("users.handover.title", { name: member.display_name })}
      confirmLabel={t("users.handover.confirm")}
      confirmReason={receiver ? undefined : t("users.handover.choose")}
      pending={handOver.isPending}
      error={handOver.error ? problemMessageOf(handOver.error, t) : null}
      onConfirm={() => handOver.mutate(receiver)}
      returnFocusTo={returnFocusTo}
    >
      <p>{t("users.handover.body", { name: member.display_name })}</p>
      {owned.data && (records || !held) && (
        <p>
          {records
            ? t("users.handover.owns", { name: member.display_name, records })
            : t("users.handover.ownsNothing", { name: member.display_name })}
        </p>
      )}
      {held && <p>{held}</p>}
      {owned.data && owned.data.mail_draft > 0 && (
        <p>{t("users.handover.draftsNote", { name: member.display_name })}</p>
      )}
      {stayed && (
        <StayedList
          result={stayed}
          member={member.display_name}
          receiver={receiverName}
        />
      )}
      {owned.isError && <ErrorLine error={owned.error} />}
      <Field label={t("users.handover.receiver")} hint={rosterHint}>
        {(control) => (
          <Select
            {...control}
            options={options}
            value={receiver}
            placeholder={t("users.handover.choose")}
            onChange={setReceiver}
          />
        )}
      </Field>
    </ConfirmModal>
  );
}
