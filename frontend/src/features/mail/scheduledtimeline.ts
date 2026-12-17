// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { calendarDay } from "../../format/calendarday";
import {
  partitionQueue,
  type QueueTab,
  queueCounts,
  type ScheduledSend,
} from "./scheduledqueue";

// The waiting queue read as a timeline: one block per calendar day on the
// reader's own wall clock, earliest first. Pure and clock-free; the caller
// hands in `now`, so a test never races a real timer.

export type Day = Readonly<{
  /** `yyyy-mm-dd` on the reader's calendar. */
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
 * A tab's rows grouped by the reader's calendar day, in time order: earliest
 * first, or latest first for History.
 */
export function dayGroups(
  sends: readonly ScheduledSend[],
  zone: string,
  tab: QueueTab = "upcoming",
): readonly Day[] {
  const sign = tab === "history" ? -1 : 1;
  const ordered = [...sends].sort(
    (a, b) =>
      sign * (Date.parse(rowMoment(a, tab)) - Date.parse(rowMoment(b, tab))),
  );
  const days: { day: string; at: string; sends: ScheduledSend[] }[] = [];
  for (const send of ordered) {
    const at = rowMoment(send, tab);
    const day = calendarDay(new Date(at), zone);
    const last = days.at(-1);
    if (last?.day === day) {
      last.sends.push(send);
    } else {
      days.push({ day, at, sends: [send] });
    }
  }
  return days;
}

/** Whether a calendar day is the reader's yesterday, today or tomorrow, or none. */
export function relativeDay(
  day: string,
  now: Date,
  zone: string,
): "yesterday" | "today" | "tomorrow" | null {
  const today = calendarDay(now, zone);
  if (day === today) return "today";
  const [year = 0, month = 1, date = 1] = today.split("-").map(Number);
  const pad = (value: number) => String(value).padStart(2, "0");
  const shifted = (by: number) => {
    const at = new Date(Date.UTC(year, month - 1, date + by));
    return `${at.getUTCFullYear()}-${pad(at.getUTCMonth() + 1)}-${pad(at.getUTCDate())}`;
  };
  if (day === shifted(1)) return "tomorrow";
  return day === shifted(-1) ? "yesterday" : null;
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

/** When a closed row closed: the delivery's time for a sent message, else its last change. */
export function closedMoment(send: ScheduledSend): string {
  return send.sent_at ?? send.updated_at;
}
