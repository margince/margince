// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { calendarDay } from "../../format/calendarday";
import {
  partitionQueue,
  queueCounts,
  type ScheduledSend,
} from "./scheduledqueue";

// The waiting queue read as a timeline: one block per calendar day on the
// reader's own wall clock, earliest first. Pure and clock-free; the caller
// hands in `now`, so a test never races a real timer.

export type Day = Readonly<{
  /** `yyyy-mm-dd` on the reader's calendar. */
  day: string;
  sends: readonly ScheduledSend[];
}>;

/** Sends in send order, grouped by the reader's calendar day. */
export function dayGroups(
  sends: readonly ScheduledSend[],
  zone: string,
): readonly Day[] {
  const ordered = [...sends].sort(
    (a, b) => Date.parse(a.scheduled_at) - Date.parse(b.scheduled_at),
  );
  const days: { day: string; sends: ScheduledSend[] }[] = [];
  for (const send of ordered) {
    const day = calendarDay(new Date(send.scheduled_at), zone);
    const last = days.at(-1);
    if (last?.day === day) {
      last.sends.push(send);
    } else {
      days.push({ day, sends: [send] });
    }
  }
  return days;
}

/** Whether a calendar day is the reader's today or tomorrow, or neither. */
export function relativeDay(
  day: string,
  now: Date,
  zone: string,
): "today" | "tomorrow" | null {
  const today = calendarDay(now, zone);
  if (day === today) return "today";
  const [year = 0, month = 1, date = 1] = today.split("-").map(Number);
  const next = new Date(Date.UTC(year, month - 1, date + 1));
  const pad = (value: number) => String(value).padStart(2, "0");
  const tomorrow = `${next.getUTCFullYear()}-${pad(next.getUTCMonth() + 1)}-${pad(next.getUTCDate())}`;
  return day === tomorrow ? "tomorrow" : null;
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
    history: [...history].sort((a, b) => closedAt(b) - closedAt(a)),
    next: [...waiting].sort(
      (a, b) => Date.parse(a.scheduled_at) - Date.parse(b.scheduled_at),
    )[0],
    counts: queueCounts(sends),
  };
}

function closedAt(send: ScheduledSend): number {
  return Date.parse(send.sent_at ?? send.updated_at);
}
