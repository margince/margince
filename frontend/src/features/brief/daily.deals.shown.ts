// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect } from "react";
import type { HomeDealRow } from "../../lib/homedeals";
import { useLinkedDeal } from "./home.focuslink";

/** How many deals the front page lists, the reader's own first, before "See all". */
const DEALS_ON_FRONT = 5;

/** The front page's few rows, plus the row a mailed link names when it is further down. */
function withLinked(
  shown: readonly HomeDealRow[],
  all: readonly HomeDealRow[],
  linked: string | undefined,
): readonly HomeDealRow[] {
  const row = linked ? all.find((deal) => deal.id === linked) : undefined;
  return row && !shown.includes(row) ? [...shown, row] : shown;
}

/**
 * The rows each group shows. The Deals page shows all, the front page the
 * first few. A deal a link points at joins them and scrolls into view.
 */
export function useShownDeals(
  mine: readonly HomeDealRow[],
  others: readonly HomeDealRow[],
  full: boolean,
  background: ReadonlySet<string>,
) {
  const linked = useLinkedDeal();
  const shownMine = full
    ? mine
    : withLinked(mine.slice(0, DEALS_ON_FRONT), mine, linked);
  const shownOthers = full
    ? others
    : withLinked(
        others
          .filter((row) => !background.has(row.id))
          .slice(0, Math.max(0, DEALS_ON_FRONT - shownMine.length)),
        others,
        linked,
      );
  useEffect(() => {
    if (!linked) return;
    document
      .querySelector('.daily-deal[aria-current="true"]')
      ?.scrollIntoView?.({ block: "center" });
  }, [linked]);
  // The reader may own none and every other deal may sit in the background.
  // The front page then still lists the first few, not an empty group.
  const fallback = !shownMine.length && !shownOthers.length;
  return {
    linked,
    shownMine,
    shownOthers: fallback ? others.slice(0, DEALS_ON_FRONT) : shownOthers,
  };
}
