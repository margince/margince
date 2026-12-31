// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { calendarDay, shiftCalendarDay } from "../format/calendarday";
import { taskDueChoice, taskDueFields } from "../lib/activitybody";

type DueFields = ReturnType<typeof taskDueFields>;

/** A task's deadline, absent for a task that has none. */
export type TaskDeadline = Readonly<{
  due_at?: string | null;
  due_has_time?: boolean;
  due_intent?: components["schemas"]["IntentTime"];
}>;

export type SnoozeKey = "tomorrow" | "nextWeek" | "dayLater" | "weekLater";

/** One quick move: the day it names and the write that makes it. */
export type SnoozeChoice = Readonly<{
  key: SnoozeKey;
  day: string;
  zone: string;
  to: DueFields;
}>;

/**
 * The deadline `days` after the later of today and the due day, with the
 * agreed wall time kept. `fromToday` says which of the two it counts from.
 */
export function snoozeBy(
  task: TaskDeadline,
  days: number,
  zone: string,
  now: Date,
): Readonly<{ day: string; zone: string; to: DueFields; fromToday: boolean }> {
  const choice = taskDueChoice(
    task.due_at,
    task.due_has_time,
    zone,
    task.due_intent,
  );
  const today = calendarDay(now, choice.zone);
  const fromToday = choice.day <= today;
  const day = shiftCalendarDay(fromToday ? today : choice.day, days);
  return {
    day,
    zone: choice.zone,
    to: taskDueFields(day, choice.time, choice.zone),
    fromToday,
  };
}

/** The two quick moves of a task: a day and a week on. */
export function snoozeChoices(
  task: TaskDeadline,
  zone: string,
  now: Date,
): readonly SnoozeChoice[] {
  const day = snoozeBy(task, 1, zone, now);
  const week = snoozeBy(task, 7, zone, now);
  return [
    { key: day.fromToday ? "tomorrow" : "dayLater", ...day },
    { key: week.fromToday ? "nextWeek" : "weekLater", ...week },
  ];
}
