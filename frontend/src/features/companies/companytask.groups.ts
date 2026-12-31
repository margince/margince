// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import type { WorkTime } from "../../design-system/workrow";
import { taskDueOnDay } from "../../format/calendarday";
import { calendarDaysUntil } from "../../format/daysuntil";
import {
  formatDayMonthNearYear,
  formatNumber,
  formatTimeOfDay,
} from "../../format/format";
import { daysPast } from "../../format/lateness";
import { translatePlural } from "../../i18n";
import { taskDueClocks } from "../../lib/companyzone";
import type { RowWords } from "../../lib/homedealrow";
import { taskStanding } from "../../lib/taskstanding";
import { stepTime } from "../../lib/worktime";

type Company360 = components["schemas"]["Company360"];
export type OpenStep = NonNullable<Company360["next_steps"]>["data"][number];

/** The runs the open tasks are listed in, in their order down the page. */
export const TASK_GROUPS = [
  "late",
  "today",
  "this_week",
  "later",
  "none",
] as const;
export type TaskGroup = (typeof TASK_GROUPS)[number];

type DueStep = Pick<
  OpenStep,
  "due_at" | "due_has_time" | "due_intent" | "overdue"
>;

type Zones = Pick<RowWords, "zone" | "companyZone">;

/** When a dated task is due: the instant to count from, and whose day it is. */
function dueOf(step: DueStep, { zone, companyZone }: Zones) {
  if (!step.due_at) return undefined;
  const hasTime = step.due_has_time === true;
  const { day } = taskDueClocks(hasTime, step.due_intent, zone, companyZone);
  const at = taskDueOnDay(step.due_at, hasTime, step.due_intent, day);
  return { at, hasTime, zone: day };
}

/**
 * The run a task belongs to at `asOf`. Mirrors `dueGroup` in
 * backend/internal/compose/attention/dayboundary.go, with tomorrow in its week.
 */
export function taskGroupOf(
  step: DueStep,
  asOf: string,
  zones: Zones,
): TaskGroup {
  const due = dueOf(step, zones);
  if (!due) return "none";
  // A task that may be done is past its day and not marked overdue.
  if (step.overdue || daysPast(Date.parse(due.at), Date.parse(asOf)).late) {
    return "late";
  }
  const { kind } = taskStanding({ ...step, due_at: due.at }, asOf, due.zone);
  if (kind === "today") return "today";
  return kind === "soon" ? "this_week" : "later";
}

/** The row's one word on time, short, with the full words for a screen reader. */
export function taskRowTime(
  step: DueStep,
  asOf: string,
  words: RowWords,
): WorkTime | undefined {
  const due = dueOf(step, words);
  if (!due) return undefined;
  const { t, locale } = words;
  const { spoken } = stepTime(
    { ...due, late: step.overdue },
    { ...words, now: Date.parse(asOf) },
  );
  const clock = () => formatTimeOfDay(due.at, locale, due.zone);
  if (step.overdue) {
    const standing = taskStanding({ ...step, due_at: due.at }, asOf, due.zone);
    const days = standing.kind === "late" ? standing.days : undefined;
    const text = days
      ? translatePlural(locale, "co.next.daysLate", days, {
          days: formatNumber(days, locale),
        })
      : due.hasTime
        ? clock()
        : t("co.next.overdue");
    return { text, spoken, tone: "danger" };
  }
  const group = taskGroupOf(step, asOf, words);
  if (group === "today") {
    const text = due.hasTime ? clock() : t("tasks.group.today");
    return { text, spoken, tone: "warning" };
  }
  const asked = new Date(asOf);
  const near = Math.abs(calendarDaysUntil(due.at, due.zone, asked)) < NEAR_DAYS;
  return {
    text: formatDayMonthNearYear(
      due.at,
      locale,
      due.zone,
      // A day this near needs no year, across New Year too.
      near ? new Date(due.at) : asked,
      group === "this_week",
    ),
    spoken,
  };
}

const NEAR_DAYS = 180;

/** The dated task that comes first. */
export function nextDue(steps: readonly OpenStep[]): OpenStep | undefined {
  const at = (step: OpenStep) => Date.parse(step.due_at ?? "");
  return steps
    .filter((step) => step.due_at)
    .reduce<OpenStep | undefined>(
      (first, step) => (first && at(first) <= at(step) ? first : step),
      undefined,
    );
}

/** Whether the reader and a colleague both hold tasks here. */
export function sharedWithReader(
  steps: readonly OpenStep[],
  readerId: string | undefined,
): boolean {
  const holders = new Set(steps.flatMap((step) => step.assignee_id ?? []));
  return readerId !== undefined && holders.size > 1 && holders.has(readerId);
}
