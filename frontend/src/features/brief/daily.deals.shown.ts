// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useState } from "react";
import { readersOwn } from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";

/** How many deals the front page lists, the reader's own first, before "See all". */
const DEALS_ON_FRONT = 5;

export function ownDeals(rows: readonly HomeDealRow[]) {
  return rows.filter(readersOwn).sort((a, b) => a.rank - b.rank);
}
export function frontDeals(mine: readonly HomeDealRow[], linked?: string) {
  return withLinked(mine.slice(0, DEALS_ON_FRONT), mine, linked);
}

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
 * first few, and both groups in full once their fold is open. A deal a link
 * points at joins them and scrolls into view.
 */
export function useShownDeals(
  mine: readonly HomeDealRow[],
  others: readonly HomeDealRow[],
  full: boolean,
  background: ReadonlySet<string>,
  linked: string | undefined,
) {
  const [open, setOpen] = useState(false);
  const shownMine = full ? mine : frontDeals(mine, linked);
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
  const first = fallback ? others.slice(0, DEALS_ON_FRONT) : shownOthers;
  const ownHidden = mine.length - shownMine.length;
  const hidden = ownHidden + others.length - first.length;
  const toggle = () => setOpen(!open);
  return {
    shownMine: open ? mine : shownMine,
    shownOthers: open ? others : first,
    fold: hidden > 0 ? { open, toggle, hidden, mine: ownHidden } : undefined,
  };
}
