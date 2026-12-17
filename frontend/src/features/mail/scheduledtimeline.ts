// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { calendarDay, shiftCalendarDay } from "../../format/calendarday";
import { formatTimeOfDay, formatWeekdayTime } from "../../format/format";
import type { Weekday } from "../../format/weekstart";
import type { Locale } from "../../i18n";
import {
  partitionQueue,
  type QueueTab,
  queueCounts,
  type ScheduledSend,
} from "./scheduledqueue";

// The queue read as a timeline on the reader's own wall clock. Each calendar
// day is a block, earliest first; History is a block per week, latest first.
// Weeks open on the locale's first day. Pure and clock-free: the caller hands
// in `now`, so a test never races a real timer.

export type Day = Readonly<{
  /** `yyyy-mm-dd` on the reader's calendar: the day, or the day that opens the week. */
  day: string;
  /** The first row's moment, which names the day in a heading. */
  at: string;
  sends: readonly ScheduledSend[];
}>;

/** Where a row stands on its tab's timeline: when it goes, or when it closed. */
export function rowMoment(send: ScheduledSend, tab: QueueTab): string {
  return tab === "history" ? closedMoment(send) : send.scheduled_at;
}

/**
 * History by calendar week, so a long log reads as a few blocks and not one
 * heading per day. Other tabs keep a block per day.
 */
export function groupingOf(tab: QueueTab): "day" | "week" {
  return tab === "history" ? "week" : "day";
}

/** A tab's rows in blocks of `groupingOf(tab)`, in the tab's time order. */
export function timelineGroups(
  sends: readonly ScheduledSend[],
  zone: string,
  tab: QueueTab,
  firstDay: Weekday,
): readonly Day[] {
  if (groupingOf(tab) === "day")
    return groupsBy(sends, zone, tab, (day) => day);
  return groupsBy(sends, zone, tab, (day) => weekOpening(day, firstDay));
}

function groupsBy(
  sends: readonly ScheduledSend[],
  zone: string,
  tab: QueueTab,
  keyOf: (day: string) => string,
): readonly Day[] {
  const sign = tab === "history" ? -1 : 1;
  const ordered = [...sends].sort(
    (a, b) =>
      sign * (Date.parse(rowMoment(a, tab)) - Date.parse(rowMoment(b, tab))),
  );
  const groups: { day: string; at: string; sends: ScheduledSend[] }[] = [];
  for (const send of ordered) {
    const at = rowMoment(send, tab);
    const day = keyOf(calendarDay(new Date(at), zone));
    const last = groups.at(-1);
    if (last?.day === day) {
      last.sends.push(send);
    } else {
      groups.push({ day, at, sends: [send] });
    }
  }
  return groups;
}

/** The day that opens a calendar day's week. */
function weekOpening(day: string, firstDay: Weekday): string {
  const weekday = new Date(`${day}T12:00:00Z`).getUTCDay();
  return shiftCalendarDay(day, -((weekday - firstDay + 7) % 7));
}

/** Whether a calendar day is the reader's yesterday, today or tomorrow, or none. */
export function relativeDay(
  day: string,
  now: Date,
  zone: string,
): "yesterday" | "today" | "tomorrow" | null {
  const today = calendarDay(now, zone);
  if (day === today) return "today";
  if (day === shiftCalendarDay(today, 1)) return "tomorrow";
  return day === shiftCalendarDay(today, -1) ? "yesterday" : null;
}

/** Whether a week, by its opening day, is the reader's current week or the one before. */
export function relativeWeek(
  opening: string,
  now: Date,
  zone: string,
  firstDay: Weekday,
): "this" | "last" | null {
  const current = weekOpening(calendarDay(now, zone), firstDay);
  if (opening === current) return "this";
  return opening === shiftCalendarDay(current, -7) ? "last" : null;
}

/**
 * The queue cut the way the page reads it, and the message that goes next.
 *
 * Only a waiting message can be next: one already handed to delivery has gone.
 * History reads newest first by the moment a row closed: the delivery's time
 * for a sent message, else its last change. So the message just sent is the
 * first row, whatever time it was scheduled for.
 */
export function readQueue(sends: readonly ScheduledSend[]) {
  const { upcoming, attention, history } = partitionQueue(sends);
  const waiting = upcoming.filter((send) => send.status === "scheduled");
  return {
    upcoming,
    attention,
    history: [...history].sort(
      (a, b) => Date.parse(closedMoment(b)) - Date.parse(closedMoment(a)),
    ),
    next: [...waiting].sort(
      (a, b) => Date.parse(a.scheduled_at) - Date.parse(b.scheduled_at),
    )[0],
    counts: queueCounts(sends),
  };
}

/** A moment in the coming days: its time when it is today, else its weekday and time. */
export function nearMoment(
  at: string,
  now: Date,
  zone: string,
  locale: Locale,
): string {
  return calendarDay(new Date(at), zone) === calendarDay(now, zone)
    ? formatTimeOfDay(at, locale, zone)
    : formatWeekdayTime(at, locale, zone);
}

/** When a closed row closed: the delivery's time for a sent message, else its last change. */
function closedMoment(send: ScheduledSend): string {
  return send.sent_at ?? send.updated_at;
}
