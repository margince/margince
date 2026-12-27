// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ChevronDown, ChevronUp } from "../../design-system/icons";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural } from "../../i18n";
import { SeeSection } from "./daily.section";

/**
 * The ways on from the front page's few deals: the ones at the reader's
 * companies open in place with their count, and the Deals page lists them all.
 */
export function DealsMore({
  total,
  others,
  fold,
  controls,
}: Readonly<{
  total: number;
  others: number;
  /** Set while the front page holds some of the other deals back. */
  fold: { open: boolean; toggle: () => void } | undefined;
  controls: string;
}>) {
  const plural = usePlural();
  const { locale } = useLocale();
  return (
    <p className="daily-deals-more">
      {fold && (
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
