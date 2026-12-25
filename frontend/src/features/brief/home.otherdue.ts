// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { itemDeadline } from "../../lib/itemdeadline";
import { useRowWords } from "../../lib/rowwords";

type WorklistItem = components["schemas"]["WorklistItem"];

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

/** `itemDeadline` for a component. */
export function useWhen() {
  const words = useRowWords();
  return (item: WorklistItem) => itemDeadline(item, words);
}
