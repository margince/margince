// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { WorklistItem } from "../../lib/worklisttypes";

/** Whether a timed meeting has started by `at`. */
export function started(item: WorklistItem, at: number): boolean {
  return (
    item.occurred_precision !== "day" &&
    item.due_at !== undefined &&
    Date.parse(item.due_at) <= at
  );
}

/** The first of `meetings`, in start order, with a start after `at`. */
export function nextMeeting(
  meetings: readonly WorklistItem[],
  at: number,
): WorklistItem | undefined {
  return meetings.find(
    (item) =>
      item.occurred_precision !== "day" &&
      item.due_at !== undefined &&
      !started(item, at),
  );
}

/**
 * Today's meetings by start. A meeting known only by its day has no start, so
 * it follows the timed ones.
 */
export function byStart(meetings: WorklistItem[]): WorklistItem[] {
  const startOf = (item: WorklistItem) =>
    item.occurred_precision === "day" || !item.due_at
      ? Number.POSITIVE_INFINITY
      : Date.parse(item.due_at);
  return [...meetings].sort((a, b) => startOf(a) - startOf(b));
}
