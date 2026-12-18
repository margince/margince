// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  TaskNextStepsPending,
  useTaskNextSteps,
} from "../../components/tasknextsteps";
import { useActivity } from "../../lib/activityread";
import { panelFor } from "../../lib/salesactions";
import type { WorklistItem } from "./worklist.queries";
import { replyTarget } from "./worklist.reply";

/**
 * The step a task's type asks for, on a queue row, as Home's card offers it.
 * A `do` task has no step beyond Done, so only a typed task reads its activity.
 */
export function RowTaskStep({ item }: Readonly<{ item: WorklistItem }>) {
  const typed =
    item.source === "task" &&
    !item.batch &&
    item.task_type !== undefined &&
    item.task_type !== "do" &&
    !!panelFor(item) &&
    !replyTarget(item) &&
    !item.move?.task_id;
  return typed ? <TypedStep activityId={item.id} /> : null;
}

function TypedStep({ activityId }: Readonly<{ activityId: string }>) {
  const read = useActivity(activityId);
  // The other ways to reach the contact stay in the task's details.
  const step = useTaskNextSteps(read.data, false);
  if (read.isPending || step.pending) return <TaskNextStepsPending />;
  return step.steps;
}
