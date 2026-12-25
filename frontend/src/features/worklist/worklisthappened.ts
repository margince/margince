// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What happened behind a row, and what waiting costs, in sentences.
//
// The row's ask says what to do and its reasons say why it ranks. Neither says
// what took place: who wrote when, which run stopped, when the task fell due.
// These lines say it from facts the row already carries, and a line whose
// facts are missing is left out rather than said without them.

import { activityDayNearYear } from "../../format/activitywhen";
import { taskDueOnDay } from "../../format/calendarday";
import { formatDayMonthNearYear } from "../../format/format.dates";
import { useNow } from "../../format/now";
import { type Locale, useLocale } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useCompanyZone } from "../../lib/companyzone";
import { useViewerZone } from "../../lib/viewerzone";
import { dealFactsText, partyName, type T } from "../../lib/worklistcopy";
import type { WorklistItem } from "../../lib/worklisttypes";
import {
  type AskReader,
  askKey,
  isOutcomeAsk,
  meetingAsk,
  outcomeAsk,
} from "./worklistask";

type Clock = Readonly<{
  locale: Locale;
  // The reader's zone, for moments they lived through.
  zone: string;
  // The record's zone, for a deadline the team agreed on.
  recordZone: string;
  now: Date;
}>;

/** The clock these sentences are dated by, for the reader on this page. */
export function useHappenedClock(): Clock {
  const { locale } = useLocale();
  const zone = useViewerZone();
  const recordZone = useCompanyZone();
  // Only the year is read off it, so the clock never ticks.
  const now = useNow(0);
  return { locale, zone, recordZone, now: new Date(now) };
}

// The sentence for each source that has one, and the facts it needs. A source
// that is absent here has nothing a sentence could add to its ask.
const EVENT: Readonly<
  Partial<
    Record<
      WorklistItem["source"],
      Readonly<{ named: MessageKey; bare?: MessageKey }>
    >
  >
> = {
  customer_waiting: {
    named: "worklist.happened.customer_waiting",
    bare: "worklist.happened.customer_waiting.bare",
  },
  awaiting_reply: {
    named: "worklist.happened.awaiting_reply",
    bare: "worklist.happened.awaiting_reply.bare",
  },
  lead_response: {
    named: "worklist.happened.lead_response",
    bare: "worklist.happened.lead_response.bare",
  },
  meeting_outcome: {
    named: "worklist.happened.meeting_outcome",
    bare: "worklist.happened.meeting_outcome.bare",
  },
  meeting_follow_up: {
    named: "worklist.happened.meeting_follow_up",
    bare: "worklist.happened.meeting_follow_up.bare",
  },
  relationship_decay: { named: "worklist.happened.relationship_decay" },
  conversation_claim: {
    named: "worklist.happened.conversation_claim",
    bare: "worklist.happened.conversation_claim.bare",
  },
  bounce: {
    named: "worklist.happened.bounce",
    bare: "worklist.happened.bounce.bare",
  },
  undelivered: {
    named: "worklist.happened.undelivered",
    bare: "worklist.happened.undelivered.bare",
  },
  automation_run: {
    named: "worklist.happened.automation_run",
    bare: "worklist.happened.automation_run.bare",
  },
  ai_work_health: {
    named: "worklist.happened.ai_work_health",
    bare: "worklist.happened.ai_work_health.bare",
  },
  failed_approval: {
    named: "worklist.happened.failed_approval",
    bare: "worklist.happened.failed_approval.bare",
  },
  deal_suggestion: {
    named: "worklist.happened.deal_suggestion",
    bare: "worklist.happened.deal_suggestion.bare",
  },
  tag_suggestion: {
    named: "worklist.happened.tag_suggestion",
    bare: "worklist.happened.tag_suggestion.bare",
  },
  domain_question: {
    named: "worklist.happened.domain_question",
    bare: "worklist.happened.domain_question.bare",
  },
};

// Who a source's sentence names: a contact for the conversation lanes, the
// stopped thing for the health lanes, the record for a suggestion.
const NAMES_THE_CAUSE = new Set<WorklistItem["source"]>([
  "automation_run",
  "capture_health",
  "ai_work_health",
]);
const NAMES_THE_RECORD = new Set<WorklistItem["source"]>([
  "failed_approval",
  "deal_suggestion",
  "tag_suggestion",
  "domain_question",
]);

/**
 * The lines that say what happened. `told` is whether the row's own event was
 * among them, which then need not open what the row asks.
 */
export function happenedLines(
  item: WorklistItem,
  t: T,
  clock: Clock,
): Readonly<{ lines: string[]; told: boolean }> {
  const why = groundsLine(item);
  const event = ownEvent(item, t, clock);
  const lines = [why, event, ...recordLines(item, t, clock)].filter(
    (line): line is string => Boolean(line),
  );
  // A deal at risk has no event of its own; its figures are what happened.
  const dealTold =
    item.source === "deal_at_risk" && dealLine(item, t, clock) !== null;
  return { lines, told: why !== null || event !== null || dealTold };
}

/** The trigger the row's maker wrote down, and the row's own event unless the pane dates it already. */
export function eventLines(
  item: WorklistItem,
  t: T,
  clock: Clock,
  dated: boolean,
): string[] {
  return [groundsLine(item), dated ? null : ownEvent(item, t, clock)].filter(
    (line): line is string => Boolean(line),
  );
}

/** The deal's figures and the last contact each way, which a task's own story leaves out. */
export function recordLines(item: WorklistItem, t: T, clock: Clock): string[] {
  const deal = dealLine(item, t, clock);
  return [...(deal ? [deal] : []), ...touchLines(item, t, clock)];
}

// The reason the row's maker wrote down: the trigger, with names. The server
// sends none rather than a stock sentence, so its absence falls back here.
function groundsLine(item: WorklistItem): string | null {
  return item.why?.text.trim() || null;
}

function ownEvent(item: WorklistItem, t: T, clock: Clock): string | null {
  return (
    eventLine(item, t, clock) ??
    taskLine(item, t, clock) ??
    meetingLine(item, t, clock)
  );
}

// The recovery step a row keeps beside its event: the one thing the event does
// not say. A null source's event already tells it, and an ask that would only
// say it again is left out.
type Advice = Readonly<{ bare: MessageKey; named?: MessageKey }>;

const ADVICE: Readonly<Partial<Record<WorklistItem["source"], Advice | null>>> =
  {
    bounce: {
      bare: "worklist.todo.bounce",
      named: "worklist.todo.bounce.named",
    },
    ai_work_health: { bare: "worklist.todo.ai_work_health" },
    deal_at_risk: null,
    customer_waiting: null,
    awaiting_reply: null,
    lead_response: null,
    meeting_outcome: null,
    meeting_follow_up: null,
    relationship_decay: null,
    undelivered: null,
    automation_run: null,
    failed_approval: null,
    deal_suggestion: null,
    tag_suggestion: null,
    domain_question: null,
    capture_health: null,
  };

// Asks whose first sentence is not the event again, so a told row keeps them.
const WHOLE_ASKS: ReadonlySet<MessageKey> = new Set<MessageKey>([
  "worklist.ask.invitation",
  "worklist.ask.task_unchecked",
  "worklist.ask.meeting_outcome.read_only",
]);

// An ask a told row still says in full, or the outcome row's calendar route.
function wholeAsk(
  item: WorklistItem,
  ask: MessageKey,
  t: T,
  told: boolean,
): string | null {
  if (WHOLE_ASKS.has(ask)) return t(ask);
  return isOutcomeAsk(ask) ? outcomeAsk(item, t, told) : null;
}

// Asks that name the step itself, which no title says.
const STEP_ASKS: ReadonlySet<MessageKey> = new Set<MessageKey>([
  "worklist.ask.booking_health",
  "worklist.ask.capture_health",
  "worklist.ask.capture_health.calendar",
  "worklist.ask.dsr",
  "worklist.ask.recipient_suggestion",
]);

/**
 * What the reader should know or do that the row's title and reasons do not say.
 * That is an ask that stands whole, or a fault's recovery step.
 */
export function adviceLine(item: WorklistItem, t: T): string | null {
  const meeting = meetingAsk(item, t);
  if (meeting) return meeting;
  const ask = askKey(item);
  const whole = ask && wholeAsk(item, ask, t, true);
  if (whole) return whole;
  const advice = adviceFor(item);
  if (!advice) return ask && STEP_ASKS.has(ask) ? t(ask) : null;
  const name = todoName(item);
  return advice.named && name ? t(advice.named, { name }) : t(advice.bare);
}

/**
 * What a row asks, by name where it knows one, or null when its event already
 * says it. A bounce, a provider failure and a failed history import keep their
 * recovery step. An RSVP ask, a changed meeting and an unchecked reminder stay
 * whole.
 */
export function todoLine(
  item: WorklistItem,
  t: T,
  told: boolean,
  reader?: AskReader,
): string | null {
  // A changed meeting's ask names who changed it, so it stays whole.
  const meeting = meetingAsk(item, t);
  if (meeting) return meeting;
  const ask = askKey(item, reader);
  const whole = ask && wholeAsk(item, ask, t, told);
  if (whole) return whole;
  const advice = adviceFor(item);
  if (advice) {
    const name = todoName(item);
    const step =
      advice.named && name ? t(advice.named, { name }) : t(advice.bare);
    // Without a dated event the failure itself must still be said.
    if (told) return step;
    if (item.source === "ai_work_health" && ask) return t(ask);
    return `${undatedFailure(item, t, name).replace(/\.$/, "")}. ${step}`;
  }
  if (!ask) return null;
  return told && advice === null ? null : t(ask);
}

// The failure, said without a date, for a row whose event has none.
function undatedFailure(
  item: WorklistItem,
  t: T,
  name: string | undefined,
): string {
  if (item.source === "capture_health")
    return name
      ? t("worklist.happened.capture_health.backfill.undated", { name })
      : t("worklist.happened.capture_health.backfill.undated.bare");
  return t("worklist.ask.bounce");
}

// The recovery step, null where the event tells it, undefined where the
// source never had one.
function adviceFor(item: WorklistItem): Advice | null | undefined {
  if (item.source === "capture_health")
    return item.kind === "backfill_failed" ? CAPTURE_BACKFILL : null;
  return Object.hasOwn(ADVICE, item.source) ? ADVICE[item.source] : undefined;
}

const CAPTURE_BACKFILL = {
  bare: "worklist.todo.capture_health.backfill",
  named: "worklist.todo.capture_health.backfill.named",
} as const satisfies Advice;

// Whom the advice names: the stopped thing, else the contact.
function todoName(item: WorklistItem): string | undefined {
  if (NAMES_THE_CAUSE.has(item.source)) return item.cause_label || undefined;
  return partyName(item);
}

/** The row's own event, for the lanes that have one apart from a date. */
export function eventLine(
  item: WorklistItem,
  t: T,
  clock: Clock,
): string | null {
  const keys =
    stateEventKeys(item) ??
    (Object.hasOwn(EVENT, item.source) ? EVENT[item.source] : undefined);
  if (!keys || !item.occurred_at) return null;
  const when = activityDayNearYear(
    item.occurred_at,
    item.occurred_precision,
    clock.locale,
    clock.zone,
    clock.now,
  );
  const name = eventName(item);
  if (name) return t(keys.named, { name, when });
  return keys.bare ? t(keys.bare, { when }) : null;
}

// A capture row's sentence follows what the connection carries. A silent one
// still syncs and only brings nothing in, so it is not called broken. A
// stalled AI run has not failed; its date is when it was queued or started.
function stateEventKeys(item: WorklistItem) {
  if (item.source === "ai_work_health" && item.kind === "stalled")
    return STATE_EVENT.aiStalled;
  if (item.source !== "capture_health") return undefined;
  // A failed history import is dated by the import, not by the last sync.
  if (item.kind === "backfill_failed") return STATE_EVENT.backfill;
  const silent = item.kind === "capture_silent";
  if (item.connection?.medium === "calendar")
    return silent ? STATE_EVENT.calendarSilent : STATE_EVENT.calendar;
  return silent ? STATE_EVENT.mailboxSilent : STATE_EVENT.mailbox;
}

const STATE_EVENT = {
  aiStalled: {
    named: "worklist.happened.ai_work_health.stalled",
    bare: "worklist.happened.ai_work_health.stalled.bare",
  },
  backfill: {
    named: "worklist.happened.capture_health.backfill",
    bare: "worklist.happened.capture_health.backfill.bare",
  },
  mailbox: {
    named: "worklist.happened.capture_health",
    bare: "worklist.happened.capture_health.bare",
  },
  mailboxSilent: {
    named: "worklist.happened.capture_health.silent",
    bare: "worklist.happened.capture_health.silent.bare",
  },
  calendar: {
    named: "worklist.happened.capture_health.calendar",
    bare: "worklist.happened.capture_health.calendar.bare",
  },
  calendarSilent: {
    named: "worklist.happened.capture_health.calendar_silent",
    bare: "worklist.happened.capture_health.calendar_silent.bare",
  },
} as const satisfies Record<string, { named: MessageKey; bare: MessageKey }>;

function eventName(item: WorklistItem): string | undefined {
  if (NAMES_THE_CAUSE.has(item.source)) return item.cause_label || undefined;
  if (NAMES_THE_RECORD.has(item.source))
    return item.subject?.label ?? item.source_record?.label ?? undefined;
  return partyName(item);
}

// A task's own deadline, against today: when it fell due and that it is open.
// A due day is a calendar date, so it reads in the company zone, as on the record.
function taskLine(item: WorklistItem, t: T, clock: Clock): string | null {
  if (item.source !== "task" && item.source !== "weekly_commitment")
    return null;
  const dueAt = deadlineOf(item);
  // A missing date is not something that happened.
  if (!dueAt) return null;
  const due = formatDayMonthNearYear(
    taskDueOnDay(dueAt, item.due_has_time, item.due_intent, clock.recordZone),
    clock.locale,
    clock.recordZone,
    clock.now,
  );
  return t(
    item.overdue ? "worklist.happened.task.overdue" : "worklist.happened.task",
    { due },
  );
}

// A row's `due_at` as a deadline. On a meeting it is the start, which is an
// activity time and is read through its precision instead.
function deadlineOf(item: WorklistItem): string | undefined {
  return item.source !== "meeting" ? item.due_at : undefined;
}

// An upcoming meeting, which has its start rather than a past moment.
function meetingLine(item: WorklistItem, t: T, clock: Clock): string | null {
  if (item.source !== "meeting" || !item.due_at) return null;
  const when = activityDayNearYear(
    item.due_at,
    item.occurred_precision,
    clock.locale,
    clock.zone,
    clock.now,
  );
  const name = partyName(item);
  return name
    ? t("worklist.happened.meeting", { name, when })
    : t("worklist.happened.meeting.bare", { when });
}

// The deal the row is about, with its own figures. Its name alone says
// nothing the title has not.
function dealLine(item: WorklistItem, t: T, clock: Clock): string | null {
  const deal = item.subject?.type === "deal" ? item.subject.label : undefined;
  const figures = dealFactsText(item, t, clock.locale, clock.recordZone);
  return deal && figures
    ? t("worklist.happened.deal", { deal, figures })
    : null;
}

// The last contact each way with whoever the row is with. A contact's moments
// count only what this reader can open, so its gap is "none you can open".
function touchLines(item: WorklistItem, t: T, clock: Clock): string[] {
  const held = item.contact?.touch
    ? { touch: item.contact.touch, name: item.contact.label, of: "contact" }
    : {
        touch: item.company?.touch,
        name: item.subject?.type === "company" ? item.subject.label : undefined,
        of: "company",
      };
  const { touch, name } = held;
  if (!touch || !name) return [];
  const gap =
    held.of === "contact"
      ? (["worklist.happened.noneFrom", "worklist.happened.noneTo"] as const)
      : (["worklist.happened.neverFrom", "worklist.happened.neverTo"] as const);
  const day = (at: string, precision: WorklistItem["occurred_precision"]) =>
    activityDayNearYear(at, precision, clock.locale, clock.zone, clock.now);
  return [
    touch.last_inbound_at
      ? t("worklist.happened.lastFrom", {
          name,
          when: day(
            touch.last_inbound_at,
            touch.last_inbound_precision ?? "instant",
          ),
        })
      : t(gap[0], { name }),
    touch.last_outbound_at
      ? t("worklist.happened.lastTo", {
          name,
          when: day(
            touch.last_outbound_at,
            touch.last_outbound_precision ?? "instant",
          ),
        })
      : t(gap[1], { name }),
  ];
}
