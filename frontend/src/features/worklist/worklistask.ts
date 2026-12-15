// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Translator } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { type CalendarChange, guestLabel } from "../../lib/calendarchange";
import { labelFor, valueFor } from "../../lib/labelfor";
import { mayOnlyRead, partyName } from "../../lib/worklistcopyreasons";
import type { WorklistItem } from "../../lib/worklisttypes";

// What a row asks of its reader, one sentence per source. A row's reasons say
// why it ranks where it does, and none of them says what to do about it.
// A null source has nothing to add to its title, controls and reasons.
//
// A Record over the contract's source union. A source the server adds fails
// the build here until it has a sentence or an explicit null.
const ASK_BY_SOURCE: Readonly<
  Record<WorklistItem["source"], MessageKey | null>
> = {
  recipient_suggestion: "worklist.ask.recipient_suggestion",
  approval: "worklist.ask.approval",
  dedupe_candidate: "worklist.ask.dedupe_candidate",
  contact_case: "worklist.ask.contact_case",
  deal_suggestion: "worklist.ask.deal_suggestion",
  tag_suggestion: "worklist.ask.tag_suggestion",
  task: null,
  brief_item: null,
  conversation_claim: null,
  customer_waiting: "worklist.ask.customer_waiting",
  lead_response: "worklist.ask.lead_response",
  deal_at_risk: "worklist.ask.deal_at_risk",
  meeting: null,
  relationship_decay: "worklist.ask.relationship_decay",
  failed_approval: "worklist.ask.failed_approval",
  dsr: "worklist.ask.dsr",
  notice_case: "worklist.ask.notice_case",
  capture_health: "worklist.ask.capture_health",
  booking_health: "worklist.ask.booking_health",
  domain_question: "worklist.ask.domain_question",
  ai_work_health: "worklist.ask.ai_work_health",
  bounce: "worklist.ask.bounce",
  undelivered: "worklist.ask.undelivered",
  automation_run: "worklist.ask.automation_run",
  notice: null,
  introduction_request: "worklist.ask.introduction_request",
  meeting_outcome: "worklist.ask.meeting_outcome",
  weekly_commitment: null,
  awaiting_reply: "worklist.ask.awaiting_reply",
  meeting_follow_up: "worklist.ask.meeting_follow_up",
  batch: null,
};

// A brief item opens on the fact that put the deal on the queue. The most
// actionable fact comes first, so the card leads with a reason, not a source.
const BRIEF_ASK_BY_REASON = [
  ["closing_soon", "worklist.ask.brief.closing_soon"],
  ["no_next_step", "worklist.ask.brief.no_next_step"],
  ["no_champion", "worklist.ask.brief.no_champion"],
] as const satisfies readonly (readonly [string, MessageKey])[];

const STALLED_ASK: MessageKey = "worklist.ask.brief.signal.stalled";

const ASK_BY_MEETING_CHANGE: Readonly<
  Record<CalendarChange["kind"], MessageKey>
> = {
  updated: "worklist.ask.meeting.updated",
  canceled: "worklist.ask.meeting.canceled",
  proposed: "worklist.ask.meeting.proposed",
  answered: "worklist.ask.meeting.answered",
};

const ASK_BY_NAMED_MEETING_CHANGE: Readonly<
  Record<CalendarChange["kind"], MessageKey>
> = {
  updated: "worklist.ask.meetingNamed.updated",
  canceled: "worklist.ask.meetingNamed.canceled",
  proposed: "worklist.ask.meetingNamed.proposed",
  answered: "worklist.ask.meetingNamed.answered",
};

// Who moved: the guest who answered or proposed, else the mail's sender, who
// is the organizer for an update or a cancellation.
function changedBy(item: WorklistItem, change: CalendarChange): string {
  if (change.by) return guestLabel(change.by);
  return partyName(item)?.trim() ?? "";
}

/**
 * The sentence a row says, naming who changed a meeting when one did. Null for
 * a row whose title and controls already say what it asks.
 */
export function askSentence(
  item: WorklistItem,
  t: Translator,
  reader?: AskReader,
): string | null {
  const meeting = meetingAsk(item, t);
  if (meeting) return meeting;
  const key = askKey(item, reader);
  if (!key) return null;
  return key === OUTCOME_ASK ? outcomeAsk(item, t, false) : t(key);
}

/** What the reader may do, which decides whether an ask offers it. */
export type AskReader = Readonly<{ canAddContacts: boolean }>;

// The queue marks a meeting that came from a calendar invitation with this kind.
const CALENDAR_MANAGED_KIND = "calendar_managed";

const OUTCOME_ASK: MessageKey = "worklist.ask.meeting_outcome";

/**
 * What an editable outcome row says. The outcome controls draw the first
 * sentence, but not calling the meeting off by its invitation, so `told` keeps that one.
 */
export function outcomeAsk(
  item: WorklistItem,
  t: Translator,
  told: boolean,
): string | null {
  // A meeting logged by hand has no invitation; it is cancelled in the app.
  if (item.kind !== CALENDAR_MANAGED_KIND) return told ? null : t(OUTCOME_ASK);
  const cancel = t("worklist.ask.meeting_outcome.cancel");
  return told ? cancel : `${t(OUTCOME_ASK)} ${cancel}`;
}

/** Whether this key is the editable outcome ask. */
export function isOutcomeAsk(key: MessageKey): boolean {
  return key === OUTCOME_ASK;
}

/** What a changed meeting asks, or undefined for a row about no meeting change. */
export function meetingAsk(
  item: WorklistItem,
  t: Translator,
): string | undefined {
  const change = item.email_summary?.calendar_change;
  if (!change) return undefined;
  const name = changedBy(item, change);
  if (item.email_summary?.calendar_invitation)
    return name
      ? t("worklist.ask.changedInvitationNamed", { name })
      : t("worklist.ask.changedInvitation");
  return name
    ? t(labelFor(ASK_BY_NAMED_MEETING_CHANGE, change.kind), { name })
    : t(labelFor(ASK_BY_MEETING_CHANGE, change.kind));
}

/**
 * The reason a brief item's ask already says, so the row does not repeat it.
 * Pass `said` only when the card drew that ask, and not while it asks whether
 * it may be done.
 */
export function askedReason(
  item: WorklistItem,
  said = true,
): string | undefined {
  if (!said || !saysOpen(item) || item.source !== "brief_item")
    return undefined;
  const kinds = new Set(item.because.map((reason) => reason.kind));
  return BRIEF_ASK_BY_REASON.find(([kind]) => kinds.has(kind))?.[0];
}

/** The sentence saying what this row asks of its reader, or null for none. */
export function askKey(
  item: WorklistItem,
  reader?: AskReader,
): MessageKey | null {
  // An invitation waits on an RSVP, not on a written answer.
  if (item.email_summary?.calendar_invitation) return "worklist.ask.invitation";
  // A reminder whose request cannot be checked will not close by itself.
  if (item.request_check) return "worklist.ask.task_unchecked";
  if (
    item.source === "capture_health" &&
    item.connection?.medium === "calendar"
  )
    return "worklist.ask.capture_health.calendar";
  if (item.source === "brief_item") return briefAskKey(item);
  // The organizer answers it; an attendee who cannot change it is reminded.
  if (item.source === "meeting_outcome" && mayOnlyRead(item))
    return "worklist.ask.meeting_outcome.read_only";
  const key = valueFor(ASK_BY_SOURCE, item.source, null);
  return key && !stockAskYields(item, reader) ? key : null;
}

// These asks are a fallback. A row yields its ask once its title, its coded
// facts or a reader who cannot act already settle the question.
function stockAskYields(item: WorklistItem, reader?: AskReader): boolean {
  switch (item.source) {
    case "contact_case":
    case "notice_case":
      // The untitled row is named "Possible duplicate contacts" or "Privacy notice owed".
      return !item.title;
    case "domain_question":
      return Boolean(
        item.domain_reason_code || item.domain_note || item.domain_context,
      );
    case "recipient_suggestion":
      // The add buttons need the right to create contacts, which not every reader of the row has.
      return (
        !reader?.canAddContacts ||
        mayOnlyRead(item) ||
        Boolean(item.detail || item.summary_parts)
      );
    default:
      return false;
  }
}

function briefAskKey(item: WorklistItem): MessageKey | null {
  const stated = askedReason(item);
  const byReason = BRIEF_ASK_BY_REASON.find(([kind]) => kind === stated);
  if (byReason) return byReason[1];
  return item.kind === "stalled" ? STALLED_ASK : null;
}

/**
 * A row that asks whether our later mail kept its promise drops the open line.
 * The question takes its place.
 */
export function saysOpen(item: WorklistItem): boolean {
  return !item.may_be_done;
}
