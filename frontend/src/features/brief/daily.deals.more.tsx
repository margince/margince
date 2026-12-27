// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ChevronDown, ChevronUp } from "../../design-system/icons";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { dealOverdue } from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { SeeSection, ShowMore } from "./daily.section";

/**
 * The ways on from the front page's few deals. Those at the reader's companies
 * open in place, with their count. When the reader's own are held back too,
 * one press opens every row. The Deals page lists every deal.
 */
export function DealsMore({
  total,
  others,
  fold,
  controls,
}: Readonly<{
  total: number;
  others: number;
  /** Set while the front page holds some deals back; `mine` counts the reader's own among `hidden`. */
  fold:
    | { open: boolean; toggle: () => void; hidden: number; mine: number }
    | undefined;
  controls: string;
}>) {
  const plural = usePlural();
  const { locale } = useLocale();
  return (
    <p className="daily-deals-more">
      {fold && fold.mine > 0 && (
        <ShowMore
          hidden={fold.hidden}
          open={fold.open}
          controls={controls}
          onToggle={fold.toggle}
        />
      )}
      {fold && fold.mine === 0 && (
        <button
          type="button"
          className="link-button daily-arrow-link"
          aria-expanded={fold.open}
          aria-controls={controls}
          onClick={fold.toggle}
        >
          {plural("daily.deals.othersCount", others, {
            count: formatNumber(others, locale),
          })}
          {fold.open ? (
            <ChevronUp aria-hidden="true" />
          ) : (
            <ChevronDown aria-hidden="true" />
          )}
        </button>
      )}
      <SeeSection
        page="deals"
        label={plural("daily.deals.seeAll", total, {
          count: formatNumber(total, locale),
        })}
      />
    </p>
  );
}

/**
 * Under "My deals" on the Deals page: on how many of them something is overdue.
 * It says that nothing is only when no row asks about a passed close date either.
 */
export function DealsLate({
  rows,
  now,
}: Readonly<{ rows: readonly HomeDealRow[]; now: number }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const late = rows.filter((row) => dealOverdue(row, now)).length;
  if (!late && rows.some((row) => row.expected_close_past)) return null;
  return (
    <p className="daily-foot">
      {late
        ? plural("daily.deals.late", late, {
            count: formatNumber(late, locale),
          })
        : t("daily.deals.noneLate")}
    </p>
  );
}
