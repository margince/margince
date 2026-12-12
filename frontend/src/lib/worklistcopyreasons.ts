import {
  activityTimeOfDay,
  formatActivityWhen,
  type OccurredPrecision,
} from "../format/activitywhen";
import {
  middayInstant,
  sameCalendarDay,
  taskDueOnDay,
} from "../format/calendarday";
import {
  calendarDaysBetween,
  formatAgreedClock,
  formatDate,
  formatDateTime,
  formatDayMonthNearYear,
  formatMoney,
  formatNumber,
} from "../format/format";
import type { Locale } from "../i18n";
import { translatePlural } from "../i18n";
import type { T } from "./worklistcopy";
import { scheduledText } from "./worklistheld";
import { daysValued, known } from "./worklistreasoncensus";
import type {
  WorklistItem,
  WorklistReason,
  WorklistValue,
} from "./worklisttypes";

// One comparator value, in the reader's notation.
//
// A magnitude in the wrong notation is a different number to the reader. A
// German reader reads "1.234", and the coerced form says something else.
function valueText(
  value: WorklistValue | undefined,
  locale: Locale,
  zone: string,
): string | null {
  if (!value) {
    return null;
  }
  switch (value.kind) {
    case "date":
      return value.date ? formatDateTime(value.date, locale, zone) : null;
    case "money":
      // Both halves or nothing. A euro sign on a figure that might be dong is
      // worse than no figure, and the scale is wrong without the currency. So
      // a value that names no currency says nothing at all.
      return value.minor == null || !value.currency
        ? null
        : formatMoney(value.minor, value.currency, locale);
    case "days":
    case "count": {
      const figure = value.days ?? value.count;
      return figure == null ? null : formatNumber(figure, locale);
    }
    case "level":
      return value.level == null ? null : formatNumber(value.level, locale);
    default:
      return null;
  }
}

// Reasons that read with an amount or a moment, needing no plural rule (day
// counts are the census's DAYS_VALUED_REASONS). A set, since a key composed for
// a reason whose sentence has nowhere to put an arrived value would not exist.
const VALUED_REASONS = {
  expected_revenue: true,
  material: true,
  below_material: true,
  // Moments, not figures: valueText renders a date in the reader's zone.
  response_due_soon: true,
  first_asked: true,
  meeting_booked: true,
} as const;

type ValuedReason = keyof typeof VALUED_REASONS;

function valued(kind: WorklistReason["kind"]): kind is ValuedReason {
  return kind in VALUED_REASONS;
}

/**
 * The reason kind that reads as a badge, not as a phrase in the line.
 *
 * "Not confirmed ready" is a state of the meeting, as `overdue` is of a deadline,
 * and not one weighed fact among several. In a `because` line it reads as
 * background; a rep scanning a rail of meetings needs it at a glance.
 *
 * So it is drawn once, as a badge, and left out of the phrase line. Said in
 * both places it would read as two separate findings about one meeting.
 */
const BADGED = "meeting_unprepared";

/**
 * The reason kinds the when line already says.
 *
 * Each is the moment in a coarser register. Said with it, a task row reads "due
 * 06.07.2026, 15:00" over "due today", and an overdue one repeats its badge. A
 * meeting reads "starts 14:12" over "starting shortly". One clock, twice, reads
 * as two findings. The moment wins: it names the hour a rep is racing.
 *
 * A set, not one kind, because the duplication is structural. `overdue` and
 * `due_today` are the two arms of one `if` in the task lane. Both are guarded by
 * the `due_at` the moment is drawn from, so naming one names half a condition.
 * `meeting_soon` fires only where the meeting has a `due_at`, which is when its
 * when line is drawn, so it never adds anything.
 *
 * The other deadline reasons stay out of this set: `closing_soon`,
 * `response_overdue` and `response_due_soon`. Their sources (`deal_at_risk`,
 * `brief_item`, `lead_response`) get null from `whenKeyFor`. Nothing draws their
 * moment, so their phrase is the only place the fact is said.
 *
 * They drop only where the moment is drawn. A row whose `due_at` the when line
 * refuses still says its phrase, or the row would lose the fact. An approval's
 * lapse instant is such a `due_at`: a fact about staged work, not a rep's debt.
 */
const SAID_BY_THE_WHEN_LINE = new Set<string>([
  "due_today",
  "overdue",
  "meeting_soon",
]);

/** Whether a reason restates the row's own moment, said wherever it is drawn. */
export function saidByTheWhenLine(kind: WorklistReason["kind"]): boolean {
  return SAID_BY_THE_WHEN_LINE.has(kind);
}

/**
 * Reasons that compare a row with the rest of the queue. They decide its rank,
 * and tell a reader nothing to act on, so no surface says them.
 */
const RANK_COMPARISONS = new Set<string>([
  "material",
  "below_material",
  "routine",
]);

// A reason kind spelled like a role key. Held in a set, so it is read as the
// reason it is and never compared the way a role decision would be.
const READ_ONLY_REASON: ReadonlySet<WorklistReason["kind"]> = new Set([
  "read_only",
]);

/** Whether this reason says the reader may see the record but not change it. */
export function saysReadOnly(reason: WorklistReason): boolean {
  return READ_ONLY_REASON.has(reason.kind);
}

/** Whether the server says the reader may see this row's record but not change it. */
export function mayOnlyRead(item: WorklistItem): boolean {
  return item.because.some(saysReadOnly);
}

/** Whether the reader pinned this row: the row's own `pinned` reason. */
export function isPinned(item: WorklistItem): boolean {
  return (item.because ?? []).some((why) => why.kind === "pinned");
}

/** The reasons a row's Details may list: every fact but a rank comparison. */
export function factReasons(item: WorklistItem): WorklistReason[] {
  return item.because.filter((reason) => !RANK_COMPARISONS.has(reason.kind));
}

/**
 * The reasons a row says in its phrase line: all but those said elsewhere.
 * The Worklist row shows `pinned` as a pin beside its name.
 */
export function phrasedReasons(
  item: WorklistItem,
  whenDrawn: boolean,
): WorklistReason[] {
  return factReasons(item).filter(
    (reason) =>
      reason.kind !== BADGED &&
      reason.kind !== "pinned" &&
      !(
        reason.kind === "expected_revenue" &&
        item.deal?.amount_minor != null &&
        item.deal.currency
      ) &&
      !(whenDrawn && saidByTheWhenLine(reason.kind)),
  );
}

/**
 * Who the row is with, by name: the message's sender when the row's contact
 * is not that sender, else the contact.
 */
export function partyName(item: WorklistItem): string | undefined {
  const mail = item.email_summary;
  if (item.contact && mail?.counterparty_contact_id === item.contact.id)
    return item.contact.label ?? mail.counterparty ?? undefined;
  return mail?.counterparty ?? item.contact?.label ?? undefined;
}

// One fact behind an item's rank. A reason about the other side names them
// when the row knows who they are.
export function reasonText(
  reason: WorklistReason,
  t: T,
  locale: Locale,
  zone: string,
  party: string | undefined,
): string | null {
  if (reason.kind === "buyer_wrote_last" && party)
    return t("worklist.because.buyer_wrote_last.named", { name: party });
  if (!known(reason.kind)) {
    // A reason this build has no sentence for is DROPPED, not printed as its
    // own key. The row keeps its other reasons and says one thing less.
    return null;
  }
  const value = valueText(reason.value, locale, zone);
  if (
    value !== null &&
    daysValued(reason.kind) &&
    (reason.value?.days ?? reason.value?.count) != null
  ) {
    const base = `worklist.because.${reason.kind}.value` as const;
    const figure = reason.value?.days ?? reason.value?.count ?? 0;
    return translatePlural(locale, base, figure, { value });
  }
  if (value !== null && valued(reason.kind)) {
    return t(`worklist.because.${reason.kind}.value` as const, { value });
  }
  return t(`worklist.because.${reason.kind}` as const);
}

// The deal's own figures, in one line: what it is worth, and when it closes.
//
// The money is on the wire. Without this line, a €160,100 deal reads only as
// "no contact for 83 days".
export function dealFactsText(
  item: WorklistItem,
  t: T,
  locale: Locale,
  zone: string,
): string | null {
  const deal = item.deal;
  if (!deal) {
    return null;
  }
  const parts: string[] = [];
  if (deal.amount_minor != null && deal.currency) {
    parts.push(formatMoney(deal.amount_minor, deal.currency, locale));
  }
  if (deal.expected_close_date) {
    parts.push(
      t(
        deal.close_date_provisional
          ? "worklist.deal.provisional"
          : "worklist.deal.closes",
        {
          date: formatDate(
            middayInstant(deal.expected_close_date, zone),
            locale,
            zone,
          ),
        },
      ),
    );
  }
  return parts.length > 0 ? parts.join(" · ") : null;
}

// Notices retain the original change date even when delivery happens later.
// A meeting's start and a task's agreed time use the reader's clock; a held
// meeting and a task's due day, the record's.
//
// Today's meeting shows the clock time alone: a rep reads it on that morning,
// and "today" is the frame they are in. Otherwise the date shows too, or a bare
// "09:00" two days out reads as this morning.
// The two moments use different clocks because they are different facts. A
// meeting starts at an instant the reader attends, so it uses their clock. A
// 09:00 Berlin call is 14:00 in Bangkok; saying 09:00 sends them five hours
// late. A task with an agreed time is such an instant too. A task due by its
// day is due on a calendar day the team agreed, so it uses the record's clock.
// Two colleagues quoting one deadline quote the same day, as `dueInstant` mints
// it.
export function whenText(
  item: WorklistItem,
  t: T,
  locale: Locale,
  viewer: string,
  record: string,
  now: Date,
): string | null {
  if (item.source === "notice" && item.notice_origin)
    return formatDateTime(item.notice_origin.occurred_at, locale, viewer);
  const held = scheduledText(item, t, locale, viewer);
  if (held) return held;
  if (!item.due_at) {
    return item.source === "task" ? t("brief.task.undated") : null;
  }
  if (
    item.source === "notice_case" &&
    item.acquisition?.deadline_is_upper_bound
  ) {
    return t("notice.latestBy", {
      date: formatDate(item.due_at, locale, viewer),
    });
  }
  if (item.source === "weekly_commitment")
    return t("worklist.when.due", {
      when: formatDate(item.due_at, locale, record),
    });
  const key = whenKeyFor(item);
  if (key === null) {
    return null;
  }
  if (item.source === "task") {
    return taskWhen(item, item.due_at, key, t, locale, viewer, record, now);
  }
  // A meeting's `due_at` is its start, as exact as the meeting is; any other
  // row's is a deadline, which always has its time.
  const when =
    item.source === "meeting"
      ? momentText(item.due_at, item.occurred_precision, locale, viewer, now)
      : momentText(item.due_at, "instant", locale, viewer, now);
  return t(key, { when });
}

// A task with an agreed time reads like any other moment: the time alone
// today, and the date and time otherwise. When the agreed zone is not the
// reader's, the agreed clock and its zone follow the reader's time. A task due
// by its day has no hour to print. Due today, the "due today" reason says it.
// A late task also says how many days late it is.
function taskWhen(
  item: WorklistItem,
  dueAt: string,
  key: "worklist.when.starts" | "worklist.when.due",
  t: T,
  locale: Locale,
  viewer: string,
  record: string,
  now: Date,
): string | null {
  if (item.due_has_time === true) {
    const intent = item.due_intent;
    const when = momentText(dueAt, "instant", locale, viewer, now);
    const sentence = t(key, {
      when:
        intent && intent.timezone !== viewer
          ? `${when} (${formatAgreedClock(dueAt, intent, locale, viewer)})`
          : when,
    });
    const late = daysLate(item, dueAt, viewer, now);
    return late > 0 ? `${sentence} · ${lateCount(locale, late)}` : sentence;
  }
  const day = taskDueOnDay(dueAt, false, item.due_intent, record);
  const late = daysLate(item, day, record, now);
  if (late > 0) {
    return `${formatDayMonthNearYear(day, locale, record, now)} · ${lateCount(locale, late)}`;
  }
  return sameCalendarDay(new Date(day), now, record)
    ? null
    : t(key, { when: formatDate(day, locale, record) });
}

// Late days are counted in the zone the due moment is printed in, so the count
// agrees with the date beside it. Home's card and the Worklist row both read
// it here, so one task never reads two ways.
function daysLate(
  item: WorklistItem,
  due: string,
  zone: string,
  now: Date,
): number {
  if (item.overdue !== true) return 0;
  return calendarDaysBetween(new Date(due), now, zone);
}

function lateCount(locale: Locale, late: number): string {
  return translatePlural(locale, "co.next.daysLate", late, {
    days: formatNumber(late, locale),
  });
}

// Which sentence the moment goes in, or null for a row whose `due_at` is not a
// clock the reader is racing. An approval's `due_at` is when the proposal
// lapses (the contract says so). Drawn as "due", "this offer goes stale" reads
// as "you are late", which is untrue about the reader's own day.
function whenKeyFor(
  item: WorklistItem,
): "worklist.when.starts" | "worklist.when.due" | null {
  if (item.source === "meeting") {
    return "worklist.when.starts";
  }
  if (
    [
      "task",
      "conversation_claim",
      "weekly_commitment",
      "dsr",
      "notice_case",
    ].includes(item.source)
  ) {
    return "worklist.when.due";
  }
  return null;
}

// The moment itself: the time alone when it falls today, the date and time
// otherwise, and the date alone when no time is known.
function momentText(
  dueAt: string,
  precision: OccurredPrecision,
  locale: Locale,
  zone: string,
  now: Date,
): string {
  const clock = sameCalendarDay(new Date(dueAt), now, zone)
    ? activityTimeOfDay(dueAt, precision, locale, zone)
    : null;
  return clock ?? formatActivityWhen(dueAt, precision, locale, zone);
}
