// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect } from "react";
import { formatMoney, formatNumber } from "../../format/format";
import { useLocale, usePlural } from "../../i18n";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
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

export function Pipeline({ data }: Readonly<{ data: HomeDeals }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const { header, deals } = data;
  if (
    !header ||
    header.masked_amounts_left_out ||
    deals.some((row) => row.amount_masked) ||
    header.open_deals !== deals.length
  )
    return null;
  const priced =
    deals.filter((row) => row.amount != null).length - header.unpriced_deals;
  if (priced <= 0 || !header.currency) return null;
  return (
    <span className="daily-foot t-num">
      {plural("daily.deals.total", header.open_deals, {
        priced: formatNumber(priced, locale),
        count: formatNumber(header.open_deals, locale),
        amount: formatMoney(header.amount_total_minor, header.currency, locale),
      })}
    </span>
  );
}

/**
 * The rows each group shows. The Deals page shows all, the front page the
 * first few. A deal a link points at joins them and scrolls into view.
 */
export function useShownDeals(
  mine: readonly HomeDealRow[],
  others: readonly HomeDealRow[],
  full: boolean,
) {
  const linked = useLinkedDeal();
  const shownMine = full
    ? mine
    : withLinked(mine.slice(0, DEALS_ON_FRONT), mine, linked);
  const shownOthers = full
    ? others
    : withLinked(
        others.slice(0, Math.max(0, DEALS_ON_FRONT - shownMine.length)),
        others,
        linked,
      );
  useEffect(() => {
    if (!linked) return;
    document
      .querySelector('.daily-deal[aria-current="true"]')
      ?.scrollIntoView?.({ block: "center" });
  }, [linked]);
  return { linked, shownMine, shownOthers };
}
