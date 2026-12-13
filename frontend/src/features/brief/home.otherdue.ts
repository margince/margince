// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";

type WorklistItem = components["schemas"]["WorklistItem"];

/**
 * Items due today or earlier, or with no date at all, are rows: the server's
 * `due_group` decides, the same one that counts them. Anything else is later.
 */
export function dueToday(item: WorklistItem): boolean {
  if (!item.due_at) return true;
  return item.due_group === "overdue" || item.due_group === "today";
}

/** One piece of other work, by its source and its id. */
export const rowKey = (item: WorklistItem) => `${item.source}:${item.id}`;

/** The row that comes due first. */
export function earliest(
  items: readonly WorklistItem[],
): WorklistItem | undefined {
  let first: WorklistItem | undefined;
  for (const item of items) {
    if (!item.due_at) continue;
    if (!first?.due_at || Date.parse(item.due_at) < Date.parse(first.due_at)) {
      first = item;
    }
  }
  return first;
}
