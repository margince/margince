// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { activityPlacedAt } from "../../format/activitywhen";
import { useLocale, useT } from "../../i18n";
import { useCompanyZone } from "../../lib/companyzone";
import { type RowWords, whenText as sheetWhen } from "../../lib/homedealrow";
import { useViewerZone } from "../../lib/viewerzone";
import { whenText } from "../../lib/worklistcopyreasons";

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

/**
 * When the row comes due, in the Worklist's own words for its kind of time. A
 * meeting that owes its outcome names its booked time as the sheet names
 * times ("13:00", "14 Dec"), never as a numeric date.
 */
export function otherDue(
  item: WorklistItem,
  words: RowWords,
  companyZone: string,
): string | undefined {
  const { t, locale, zone, now } = words;
  if (item.source === "meeting_outcome" && item.occurred_at) {
    const precision = item.occurred_precision;
    const placed = activityPlacedAt({ at: item.occurred_at, precision }, zone);
    return t("worklist.when.scheduled", {
      when: sheetWhen(placed, precision !== "day", words),
    });
  }
  return (
    whenText(item, t, locale, zone, companyZone, new Date(now)) ?? undefined
  );
}

/** `otherDue` for a component: the reader's words and zones are read here. */
export function useWhen(): (
  item: WorklistItem,
  now: number,
) => string | undefined {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const companyZone = useCompanyZone();
  return (item, now) => otherDue(item, { t, locale, zone, now }, companyZone);
}
