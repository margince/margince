// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { RowWords } from "./homedealrow";
import { whenText } from "./worklistcopyreasons";
import type { WorklistItem } from "./worklisttypes";
import { itemTime } from "./worktime";

/** When the row comes due and whether that is late, in the words of the Worklist. */
export function itemDeadline(
  item: WorklistItem,
  words: RowWords,
): Readonly<{ text: string; late: boolean }> | undefined {
  const { t, locale, zone, companyZone, now } = words;
  const own = whenText(item, t, locale, zone, companyZone, new Date(now));
  const late = item.overdue === true;
  // A task's own words are the shorter ones, and name the zone its time was agreed in.
  if (own && item.source === "task") return { text: own, late };
  // A quiet deal's date is its close, and its time counts the silence.
  const listed =
    item.due_at && item.source !== "deal_at_risk"
      ? itemTime(item, words)
      : undefined;
  if (listed) return { text: listed.spoken, late: listed.late === true };
  return own ? { text: own, late } : undefined;
}
