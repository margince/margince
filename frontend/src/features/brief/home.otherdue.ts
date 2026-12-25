// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import type { RowWords } from "../../lib/homedealrow";
import { useRowWords } from "../../lib/rowwords";
import { whenText } from "../../lib/worklistcopyreasons";
import { itemTime } from "../../lib/worktime";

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

/** When the row comes due and whether that is late, in the words of the Worklist. */
export function otherDue(
  item: WorklistItem,
  words: RowWords,
): Readonly<{ text: string; late: boolean }> | undefined {
  // A quiet deal's date is its close, and its time counts the silence. A task's
  // words here also name the zone a colleague agreed its time in.
  const listed =
    item.due_at && item.source !== "deal_at_risk" && item.source !== "task"
      ? itemTime(item, words)
      : undefined;
  if (listed) return { text: listed.spoken, late: listed.late === true };
  const { t, locale, zone, companyZone, now } = words;
  const text = whenText(item, t, locale, zone, companyZone, new Date(now));
  return text ? { text, late: item.overdue === true } : undefined;
}

/** `otherDue` for a component. */
export function useWhen() {
  const words = useRowWords();
  return (item: WorklistItem) => otherDue(item, words);
}
