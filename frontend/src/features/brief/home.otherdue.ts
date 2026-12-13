// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { useLocale, useT } from "../../i18n";
import { useCompanyZone } from "../../lib/companyzone";
import { useViewerZone } from "../../lib/viewerzone";
import { whenText } from "../../lib/worklistcopyreasons";
import type { RowWords } from "./home.dealrow";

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

/** When the row comes due, in the Worklist's own words for its kind of time. */
export function otherDue(
  item: WorklistItem,
  { t, locale, zone, now }: RowWords,
  companyZone: string,
): string | undefined {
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
