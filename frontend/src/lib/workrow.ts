// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What a row of work says: who it is about, what to do, and when. The drawer's
// lists and the full Worklist draw one `WorkRow` from these words.

import { avatarKindOf } from "../design-system/avatarfallback";
import type { WorkMark, WorkTime } from "../design-system/workrow";
import type { ActivityMoment } from "../format/activitywhen";
import { useNow } from "../format/now";
import { type Translator, useLocale, useT } from "../i18n";
import { useCompanyZone } from "./companyzone";
import { dealSentence, dealStateWord } from "./homedealrow";
import type { HomeDealRow } from "./homedeals";
import { valueFor } from "./labelfor";
import { useMe } from "./session";
import { displayedTitle } from "./systemdisplay";
import { useViewerZone } from "./viewerzone";
import { leadAwaitsReply, type WorkEntry } from "./workkind";
import {
  briefContextTitle,
  itemTitle,
  partyName,
  readerTask,
  sentenceTitled,
  type Viewer,
} from "./worklistcopy";
import { conditionOf, eyebrowKeyFor } from "./worklisteyebrow";
import { WORKLIST_KINDS } from "./worklistkinds.gen";
import type { WorklistItem } from "./worklisttypes";
import {
  dealTime,
  itemMessage,
  itemTime,
  sinceTime,
  stepTime,
  type TimeWords,
  waitText,
} from "./worktime";

type HomeLeadRow = Extract<WorkEntry, { kind: "lead" }>["lead"];

/** The reader's words, clock and zones, and the reader. */
export type WorkWords = TimeWords & Readonly<{ viewer?: Viewer }>;

/** A row of work in words. `mark` is absent for work with no record. */
export type WorkRowWords = Readonly<{
  who: string;
  /** The record `who` names. A deal's mark is its company's. */
  recordId?: string;
  /** What to do or what happened, without the company `what` adds. */
  step?: string;
  what?: string;
  mark?: WorkMark;
  time?: WorkTime;
}>;

/** The reader's words for a list of rows. The clock moves once a minute. */
export function useWorkWords(): WorkWords {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const companyZone = useCompanyZone();
  const viewer = useMe(false).data?.user;
  const now = useNow(60_000);
  return { t, locale, zone, companyZone, viewer, now };
}

export function entryWords(entry: WorkEntry, words: WorkWords): WorkRowWords {
  switch (entry.kind) {
    case "deal":
      return dealWorkWords(entry.deal, words);
    case "lead":
      return leadWorkWords(entry.lead, words);
    case "other":
      return itemWorkWords(entry.item, words);
  }
}

const joined = (...parts: readonly (string | null | undefined)[]) =>
  parts.filter(Boolean).join(" · ") || undefined;

export function dealWorkWords(
  deal: HomeDealRow,
  words: WorkWords,
): WorkRowWords {
  const { company } = deal;
  return {
    who: deal.name,
    what: dealStep(deal, words),
    mark: company
      ? { kind: "company", name: company.name, identity: company.id }
      : { kind: "deal", name: deal.name, identity: deal.id },
    time: dealTime(deal, words),
  };
}

/** The deal is on the list because the customer wrote. */
export const isNewMessage = ({ source }: HomeDealRow): boolean =>
  source.kind === "review" &&
  !source.delivery_issue &&
  (source.activity_kind === "email" || source.activity_kind === "message");

function dealStep(deal: HomeDealRow, { t }: WorkWords): string | undefined {
  const { source } = deal;
  if (source.delivery_issue || deal.pause_ends_at)
    return dealStateWord(deal, t);
  const task = source.task_title?.trim();
  if (task) return task;
  if (source.kind === "readiness") return t("workRow.deal.readiness");
  if (isNewMessage(deal)) return t("workRow.deal.message");
  return dealSentence(deal, t);
}

/** The next attempt's subject when somebody typed it. An older server does not say. */
const typedAttempt = ({ next_attempt: attempt }: HomeLeadRow) =>
  attempt?.subject_by_system === false ? attempt.subject?.trim() : undefined;

export function leadWorkWords(
  lead: HomeLeadRow,
  words: WorkWords,
): WorkRowWords {
  return {
    who: lead.name,
    what: joined(lead.company?.trim(), typedAttempt(lead)),
    mark: { kind: "lead", name: lead.name, identity: lead.id },
    time: leadTime(lead, words),
  };
}

/** When the lead last wrote, or came in where no message is on file. */
const leadWrote = (lead: HomeLeadRow): ActivityMoment =>
  lead.last_inbound_at
    ? {
        at: lead.last_inbound_at,
        precision: lead.last_inbound_precision ?? "instant",
      }
    : { at: lead.arrived_at, precision: "instant" };

type Wait = Readonly<{ text: string; late: boolean }>;

/** The row's wait as the pane says it, for one who waits for our reply. */
export function entryWait(
  entry: WorkEntry,
  words: WorkWords,
): Wait | undefined {
  if (entry.kind === "lead" && leadAwaitsReply(entry.lead))
    return {
      text: waitText(
        leadWrote(entry.lead),
        words,
        entry.lead.state === "reply_due",
      ),
      late: leadTime(entry.lead, words)?.late === true,
    };
  if (entry.kind !== "other" || entry.item.source !== "customer_waiting")
    return undefined;
  const message = itemMessage(entry.item);
  return (
    message && {
      text: waitText(message, words, false),
      late: itemTime(entry.item, words)?.late === true,
    }
  );
}

function leadTime(lead: HomeLeadRow, words: WorkWords): WorkTime | undefined {
  if (leadAwaitsReply(lead)) {
    const wrote = leadWrote(lead);
    // On the day itself only a passed reply target makes the wait late.
    const overdue =
      !!lead.reply && Date.parse(lead.reply.sla_deadline_at) < words.now;
    return sinceTime(wrote, words, "they", (days) => days > 0 || overdue);
  }
  const attempt = lead.next_attempt;
  return attempt?.at
    ? stepTime({ at: attempt.at, hasTime: attempt.has_time }, words)
    : undefined;
}

/** The record the item is filed under. A message or a meeting is no record. */
function recordOf({ subject }: WorklistItem): WorkMark | undefined {
  const name = subject?.label?.trim();
  return subject && name && subject.type !== "activity"
    ? { kind: avatarKindOf(subject.type), name, identity: subject.id }
    : undefined;
}

/** The one at the other end: who wrote, or who the meeting is with. */
function partyOf(item: WorklistItem): WorkMark | undefined {
  const name = partyName(item)?.trim();
  if (name)
    return {
      kind: "human",
      name,
      identity:
        item.email_summary?.counterparty_contact_id ?? item.contact?.id ?? name,
    };
  const guest = item.room?.participants[0];
  return guest
    ? { kind: "human", name: guest.full_name, identity: guest.contact_id }
    : undefined;
}

/** The first of the records a merge is about; the row's second line says so. */
function duplicateOf(item: WorklistItem): WorkMark | undefined {
  const side = item.pair?.left ?? item.contact_case?.members[0];
  return side?.label
    ? {
        kind: item.pair ? avatarKindOf(item.kind ?? "") : "human",
        name: side.label,
        identity: side.id,
      }
    : undefined;
}

function whoOf(item: WorklistItem): WorkMark | undefined {
  switch (item.source) {
    // Work with somebody goes by their name, whatever record it is filed under.
    case "customer_waiting":
    case "awaiting_reply":
    case "meeting":
    case "meeting_follow_up":
    case "meeting_outcome":
    case "bounce":
    case "undelivered":
      return partyOf(item) ?? recordOf(item);
    case "dedupe_candidate":
    case "contact_case":
      return duplicateOf(item) ?? recordOf(item);
    // These name no record. A domain, a rule and a mailbox are their own title.
    case "batch":
    case "domain_question":
    case "recipient_suggestion":
    case "ai_work_health":
    case "automation_run":
    case "booking_health":
    case "capture_health":
      return undefined;
    case "approval":
    case "brief_item":
    case "conversation_claim":
    case "deal_at_risk":
    case "deal_suggestion":
    case "dsr":
    case "failed_approval":
    case "introduction_request":
    case "lead_response":
    case "notice":
    case "notice_case":
    case "relationship_decay":
    case "tag_suggestion":
    case "task":
    case "weekly_commitment":
      return recordOf(item) ?? partyOf(item);
    default:
      return newerSource(item.source) ?? recordOf(item);
  }
}

// A newer server can send a source this build does not know; tsc cannot.
function newerSource(_source: never): undefined {
  return undefined;
}

const kindTitle = ({ source }: WorklistItem, t: Translator) =>
  t(
    valueFor(WORKLIST_KINDS, source, undefined)?.titleKey ??
      "worklist.untitled.generic",
  );

const titleOf = (item: WorklistItem, { t, locale, viewer }: WorkWords) =>
  itemTitle(readerTask(sentenceTitled(item), viewer, t), t, locale, true);

// Whose company the row says beside the step: the one its contact works for.
const WITH_COMPANY: ReadonlySet<WorklistItem["source"]> = new Set<
  WorklistItem["source"]
>([
  "customer_waiting",
  "awaiting_reply",
  "meeting",
  "meeting_follow_up",
  "meeting_outcome",
]);

const companyBeside = ({ source, contact }: WorklistItem) =>
  WITH_COMPANY.has(source) ? contact?.employer?.company_name : undefined;

/** What to do about the record in `who`, without its name said again. */
function stepOf(item: WorklistItem, words: WorkWords): string | undefined {
  const { t } = words;
  switch (item.source) {
    case "customer_waiting":
    case "awaiting_reply":
      // The message's subject as it stands: the group says who waits.
      return displayedTitle(item)?.trim() || kindTitle(item, t);
    case "meeting":
    case "meeting_follow_up":
    case "meeting_outcome":
      return displayedTitle(item)?.trim()
        ? titleOf(item, words)
        : kindTitle(item, t);
    case "brief_item":
      return (
        briefContextTitle(item) ?? item.verdict?.line ?? t(eyebrowKeyFor(item))
      );
    case "deal_at_risk":
      return t(
        item.kind === "close_overdue" ? "workRow.pastClose" : "workRow.quiet",
      );
    case "lead_response":
      return t("workRow.firstReply");
    case "relationship_decay":
      return t("workRow.noContact");
    default:
      return titleOf(item, words);
  }
}

/** The second line of an item that goes by its own title. */
function kindOf(item: WorklistItem, { t }: WorkWords): string | undefined {
  switch (item.source) {
    case "domain_question":
    case "recipient_suggestion":
      return kindTitle(item, t);
    default:
      return conditionOf(item, t) ?? undefined;
  }
}

/** A deal is drawn as its company, as Home's own deals are. */
const companyMark = (
  { subject, deal_company: company }: WorklistItem,
  mark: WorkMark,
): WorkMark | undefined =>
  company && subject?.id === mark.identity
    ? { kind: "company", name: company.name, identity: company.id }
    : undefined;

export function itemWorkWords(
  item: WorklistItem,
  words: WorkWords,
): WorkRowWords {
  const time = itemTime(item, words);
  const mark = whoOf(item);
  if (mark) {
    const step = stepOf(item, words);
    const what = joined(step, companyBeside(item));
    return {
      who: mark.name,
      recordId: mark.identity,
      step: step === mark.name ? undefined : step,
      what: what === mark.name ? undefined : what,
      mark: companyMark(item, mark) ?? mark,
      time,
    };
  }
  const who = titleOf(item, words);
  const what = item.batch ? undefined : kindOf(item, words);
  const step = what === who ? undefined : what;
  return { who, step, what: step, time };
}
