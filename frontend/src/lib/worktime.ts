// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// When a piece of work is due, or how long somebody has waited. Every list of work
// shares one short form, and a screen reader hears the full words.

import type { WorkTime } from "../design-system/workrow";
import {
  type ActivityMoment,
  activityCalendarDays,
  activityDay,
  activityDayNearYear,
  activityDaysAway,
  activityTimeOfDay,
} from "../format/activitywhen";
import { calendarDay, taskDueOnDay, taskDueZone } from "../format/calendarday";
import {
  calendarDaysBetween,
  formatDateAbbrev,
  formatDayLong,
  formatDayMonthNearYear,
  formatNumber,
  formatTimeOfDay,
} from "../format/format";
import { translatePlural } from "../i18n";
import { dueText, type RowWords, readersOwn, whenText } from "./homedealrow";
import type { HomeDealRow } from "./homedeals";
import type { WorklistItem } from "./worklisttypes";

type Moment = Readonly<{
  at: string;
  hasTime: boolean;
  zone: string;
  /** Whether it is late, where the server or the kind of date decides that. */
  late?: boolean;
}>;

type WhenKey = "home.due.margince" | "worklist.when.due";

const daysAgo = (at: string, zone: string, now: number) =>
  calendarDaysBetween(new Date(at), new Date(now), zone);

function dayInFull(at: string, zone: string, { locale, now }: RowWords) {
  const year = (instant: Date) => calendarDay(instant, zone).slice(0, 4);
  return year(new Date(at)) === year(new Date(now))
    ? formatDayLong(at, locale, zone)
    : formatDateAbbrev(at, locale, zone);
}

/** A moment as the row's short form, with its full words. */
function moment(
  { at, hasTime, zone, late }: Moment,
  words: RowWords,
  key: WhenKey,
): WorkTime {
  const { t, locale, now } = words;
  const days = daysAgo(at, zone, now);
  const passed = late ?? (days > 0 || (hasTime && Date.parse(at) < now));
  if (passed && days > 0) {
    const figure = formatNumber(days, locale);
    return {
      text: t("workRow.time.late", { days: figure }),
      spoken: translatePlural(locale, "workRow.time.lateFull", days, {
        days: figure,
        date: dayInFull(at, zone, words),
      }),
      late: true,
    };
  }
  const clock = hasTime ? formatTimeOfDay(at, locale, zone) : undefined;
  if (days === 0) {
    const text = clock ?? t("home.due.today");
    return passed && clock
      ? {
          text,
          spoken: t("workRow.time.lateToday", { time: clock }),
          late: true,
        }
      : { text, spoken: t(key, { when: text }) };
  }
  const when = [dayInFull(at, zone, words), clock].filter(Boolean).join(", ");
  return {
    text: formatDayMonthNearYear(at, locale, zone, new Date(now)),
    spoken: t(key, { when }),
  };
}

/** The day of a message or a meeting in full. A day entry keeps its own date. */
const activityDayInFull = (
  { at, precision }: ActivityMoment,
  words: RowWords,
) =>
  activityDay(at, precision, words.locale, words.zone, (day, _locale, zone) =>
    dayInFull(day, zone, words),
  );

/** How long they have waited for us, in words, for the pane beside the row. */
export function waitText(
  message: ActivityMoment,
  { t, locale, zone, now }: RowWords,
  /** Nobody has answered them at all yet. */
  first: boolean,
): string {
  const days = activityCalendarDays(message, now, zone);
  if (days === 0)
    return t(first ? "workRow.waitFirst.today" : "workRow.wait.today");
  return translatePlural(
    locale,
    first ? "workRow.waitFirst" : "workRow.wait",
    days,
    { days: formatNumber(days, locale) },
  );
}

/** How long ago the last message was, and whose it was. */
export function sinceTime(
  message: ActivityMoment,
  words: RowWords,
  from: "they" | "you",
  /** Whether a wait of that many days is late. */
  isLate: (days: number) => boolean,
): WorkTime {
  const { t, locale, zone, now } = words;
  const days = activityCalendarDays(message, now, zone);
  const late = isLate(days);
  if (days === 0)
    return {
      text: t("home.due.today"),
      spoken: t(`workRow.time.${from}Today`),
      late,
    };
  const figure = formatNumber(days, locale);
  return {
    text: t("workRow.time.days", { days: figure }),
    spoken: translatePlural(locale, `workRow.time.${from}`, days, {
      days: figure,
      date: activityDayInFull(message, words),
    }),
    late,
  };
}

/** The due time of a deal's or a lead's next step. */
export function stepTime(
  due: Readonly<{ at: string; hasTime: boolean; late?: boolean }>,
  words: RowWords,
  key: WhenKey = "worklist.when.due",
): WorkTime {
  return moment(
    { ...due, zone: taskDueZone(due.hasTime, words.zone, words.companyZone) },
    words,
    key,
  );
}

/** Whether a deal's deadline makes the reader late: Margince's own check and a colleague's do not. */
export const dealLate = (row: HomeDealRow, now: number): boolean =>
  !!row.due &&
  row.due.owner !== "margince" &&
  readersOwn(row) &&
  Date.parse(row.due.at) < now;

export function dealTime(
  row: HomeDealRow,
  words: RowWords,
): WorkTime | undefined {
  const { due } = row;
  if (!due) return undefined;
  const step = { at: due.at, hasTime: due.has_time };
  const late = dealLate(row, words.now);
  // A window the buyer gave has ended, which no count of days late describes.
  if (due.window_passed)
    return {
      text: stepTime({ ...step, late: false }, words).text,
      spoken: dueText(row, words) ?? "",
      late,
    };
  return stepTime(
    { ...step, late },
    words,
    due.owner === "margince" ? "home.due.margince" : undefined,
  );
}

function dueMoment(item: WorklistItem, words: RowWords): Moment | undefined {
  // A meeting's `due_at` is its start, which `meetingTime` reads.
  const due = item.source === "meeting" ? undefined : item.due_at;
  if (!due) return undefined;
  const { zone, companyZone } = words;
  const late = item.overdue === true;
  // A legal deadline counts in the reader's days.
  if (item.source === "dsr" || item.source === "notice_case")
    return { at: due, hasTime: false, zone, late };
  // Only a task says whether its date has a time. A weekly commitment has none.
  const hasTime =
    item.source === "task"
      ? item.due_has_time === true
      : item.source !== "weekly_commitment";
  const at = hasTime
    ? due
    : taskDueOnDay(due, false, item.due_intent, companyZone);
  return { at, hasTime, zone: hasTime ? zone : companyZone, late };
}

function itemDue(item: WorklistItem, words: RowWords): WorkTime | undefined {
  const due = dueMoment(item, words);
  return due && moment(due, words, "worklist.when.due");
}

/** The day or the clock an item comes due, bare, for a sentence that says "due" itself. */
export function itemDueWhen(item: WorklistItem, words: RowWords): string {
  const due = dueMoment(item, words);
  return due
    ? whenText(due.at, due.hasTime, { ...words, companyZone: due.zone })
    : "";
}

/** A legal deadline counts in days, and can be the latest day the duty allows. */
function legalTime(item: WorklistItem, words: RowWords): WorkTime | undefined {
  const due = dueMoment(item, words);
  if (!due) return undefined;
  const { at, zone, late } = due;
  const { t, locale, now } = words;
  const time = moment(due, words, "worklist.when.due");
  const days = daysAgo(at, zone, now);
  // The server knows the hour: a deadline of today can have passed.
  const sinceToday = late && days <= 0;
  const passed = sinceToday
    ? t("workRow.time.lateSinceToday")
    : late &&
      translatePlural(locale, "co.next.daysLate", days, {
        days: formatNumber(days, locale),
      });
  const { text } = time;
  if (item.acquisition?.deadline_is_upper_bound) {
    const latest = t("notice.latestBy", { date: dayInFull(at, zone, words) });
    return passed
      ? { text, spoken: `${latest}, ${passed}`, late }
      : { text, spoken: latest };
  }
  return sinceToday && passed ? { text, spoken: passed, late } : time;
}

/** The message an item's wait counts from. */
export function itemMessage({
  occurred_at: at,
  occurred_precision: precision,
  email_summary: mail,
}: WorklistItem): ActivityMoment | undefined {
  if (at) return { at, precision };
  return mail
    ? { at: mail.occurred_at, precision: mail.occurred_precision }
    : undefined;
}

function itemSince(
  item: WorklistItem,
  words: RowWords,
  from: "they" | "you",
): WorkTime | undefined {
  const message = itemMessage(item);
  if (!message) return undefined;
  // The server marks a mail that asks nothing, or that nobody is waiting on.
  const waits = from === "they" && item.consequence === "buyer_waits";
  return sinceTime(message, words, from, (days) => waits && days > 0);
}

/** When a meeting is or was. It is a fact, so it is never late. */
function meetingTime(
  meeting: ActivityMoment,
  words: RowWords,
  key: "worklist.when.starts" | "worklist.when.scheduled",
): WorkTime {
  const { at, precision } = meeting;
  const { t, locale, zone, companyZone, now } = words;
  const clock = activityTimeOfDay(at, precision, locale, zone);
  if (activityDaysAway(at, precision, now, zone, companyZone) === 0) {
    const text = clock ?? t("home.due.today");
    return { text, spoken: t(key, { when: text }) };
  }
  const when = [activityDayInFull(meeting, words), clock]
    .filter(Boolean)
    .join(", ");
  return {
    text: activityDayNearYear(at, precision, locale, zone, new Date(now)),
    spoken: t(key, { when }),
  };
}

/** How long a quiet deal has been quiet. It is a fact, so it is never late. */
function quietTime(
  { kind, deal }: WorklistItem,
  { t, locale }: RowWords,
): WorkTime | undefined {
  const days = deal?.quiet_days;
  if (!days || kind === "close_overdue") return undefined;
  const figure = formatNumber(days, locale);
  return {
    text: t("workRow.time.days", { days: figure }),
    spoken: translatePlural(locale, "worklist.because.quiet_days.value", days, {
      value: figure,
    }),
  };
}

/** The time of a Worklist item, or nothing for one that races no clock. */
export function itemTime(
  item: WorklistItem,
  words: RowWords,
): WorkTime | undefined {
  switch (item.source) {
    case "customer_waiting":
      return itemSince(item, words, "they");
    case "awaiting_reply":
      return itemSince(item, words, "you");
    case "meeting":
      return item.due_at
        ? meetingTime(
            { at: item.due_at, precision: item.occurred_precision },
            words,
            "worklist.when.starts",
          )
        : undefined;
    case "meeting_outcome":
    case "meeting_follow_up":
      return item.occurred_at
        ? meetingTime(
            { at: item.occurred_at, precision: item.occurred_precision },
            words,
            "worklist.when.scheduled",
          )
        : undefined;
    case "deal_at_risk":
      return quietTime(item, words);
    case "dsr":
    case "notice_case":
      return legalTime(item, words);
    case "conversation_claim":
    case "introduction_request":
    case "lead_response":
    case "task":
    case "weekly_commitment":
      return itemDue(item, words);
    // An approval's or a suggestion's date is when it lapses, which is no clock
    // the reader is racing.
    case "approval":
    case "contact_case":
    case "deal_suggestion":
    case "dedupe_candidate":
    case "domain_question":
    case "recipient_suggestion":
    case "tag_suggestion":
    case "brief_item":
    case "relationship_decay":
    case "ai_work_health":
    case "automation_run":
    case "batch":
    case "booking_health":
    case "bounce":
    case "capture_health":
    case "failed_approval":
    case "notice":
    case "undelivered":
      return undefined;
    default:
      return unknownSource(item.source);
  }
}

// A newer server can send a source this build does not know; tsc cannot.
function unknownSource(_source: never): undefined {
  return undefined;
}
