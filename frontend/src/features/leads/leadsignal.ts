// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { taskDueOnDay } from "../../format/calendarday";
import { calendarDaysUntil } from "../../format/daysuntil";
import { allowsReplyClock } from "../../lib/leadassessment";
import {
  lastActivityMoment,
  type RowSignal,
  spanAge,
  touchSignal,
} from "../../lib/rowsignal";

type Lead = components["schemas"]["Lead"];

/**
 * A lead row's signal. An owed first reply comes first, since the queue is
 * ordered by it. Then the next open task, its day before its words, and last
 * the last touch.
 */
export function leadSignal(
  lead: Lead,
  now: number,
  zone: string,
): RowSignal | null {
  return (
    replySignal(lead, now) ??
    nextStepSignal(lead, now, zone) ??
    touchSignal(lastActivityMoment(lead), now, zone)
  );
}

// The server's state says at risk and breached; the clock says how long.
function replySignal(lead: Lead, now: number): RowSignal | null {
  if (!allowsReplyClock(lead) || !lead.sla_state || !lead.sla_deadline_at) {
    return null;
  }
  const left = Date.parse(lead.sla_deadline_at) - now;
  if (lead.sla_state === "breached" || left <= 0) {
    return { kind: "replyOverdue", by: spanAge(-left) };
  }
  return {
    kind: "replyDue",
    within: spanAge(left),
    soon: lead.sla_state === "at_risk",
  };
}

function nextStepSignal(
  lead: Lead,
  now: number,
  zone: string,
): RowSignal | null {
  const subject = lead.next_task_subject ?? null;
  if (!subject && !lead.next_task_due_at) {
    return null;
  }
  const due = lead.next_task_due_at ? nextTaskDueOn(lead, zone) : null;
  const until = due ? calendarDaysUntil(due, zone, new Date(now)) : 0;
  return { kind: "nextStep", due, overdueDays: Math.max(0, -until), subject };
}

/** The instant that reads as the lead's next task's due day in the record's zone. */
export function nextTaskDueOn(lead: Lead, zone: string): string {
  return taskDueOnDay(
    lead.next_task_due_at ?? "",
    lead.next_task_due_has_time,
    lead.next_task_due_intent,
    zone,
  );
}
