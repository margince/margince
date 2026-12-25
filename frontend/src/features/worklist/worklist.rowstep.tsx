// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { HOLDER_REVIEW } from "../../components/heldconversation";
import {
  TaskNextStepsPending,
  useTaskNextSteps,
} from "../../components/tasknextsteps";
import { useActivity } from "../../lib/activityread";
import { panelFor } from "../../lib/salesactions";
import type { WorklistItem } from "./worklist.queries";
import { replyTarget } from "./worklist.reply";

/** What a task's type offers on its row, beside Done. */
export type RowStep = Readonly<{
  /** The one step the type asks for. */
  lead?: ReactNode;
  /** The other ways to reach the contact, and the contact to open. */
  menu?: ReactNode;
  /** Answers of equal weight, which stand under the row. */
  below?: ReactNode;
}>;

const NO_STEP: RowStep = {};

/**
 * The step a task's type asks for, on a queue row, as Home's card offers it.
 * A `do` task has no step beyond Done, so only a typed task reads its activity.
 */
export function useRowStep(item: WorklistItem): RowStep {
  const typed =
    item.source === "task" &&
    !item.batch &&
    item.task_type !== undefined &&
    item.task_type !== "do" &&
    !!panelFor(item) &&
    !replyTarget(item) &&
    !item.move?.task_id;
  const read = useActivity(typed ? item.id : undefined, typed);
  const task = read.data;
  // A mail nobody may send is no way in: the menu keeps the ways that work.
  const refused =
    !!task?.email_target?.refusal && task.reply_channel !== "call";
  const step = useTaskNextSteps(task, false, true, refused);
  if (!typed) return NO_STEP;
  if (read.isPending || step.pending) return { lead: <TaskNextStepsPending /> };
  if (task?.source_system === HOLDER_REVIEW)
    return { below: step.steps, menu: step.others };
  return { lead: step.steps, menu: step.others };
}
