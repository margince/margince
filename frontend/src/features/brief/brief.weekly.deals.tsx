// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AppLink } from "../../design-system/applink";
import { PanelRow } from "../../design-system/panel";
import {
  formatDayMonthNearYear,
  formatMoney,
  formatNumber,
} from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { useCompanyZone } from "../../lib/companyzone";
import { routeHash } from "../../lib/router";
import type { WeeklyReview } from "./brief.queries";

/** How many deals moved stage, at the end of the section's label. */
export function MovedCount({ count }: Readonly<{ count: number }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  return (
    <span className="t-caption">
      {plural("brief.report.movedCount", count, {
        count: formatNumber(count, locale),
      })}
    </span>
  );
}

type Deal = WeeklyReview["deals"][number];

/** The deal's name, linked. The label was frozen with the review, so a deal
 *  renamed since still reads as it did that week. */
function DealName({ deal }: Readonly<{ deal: Deal }>) {
  return (
    <AppLink
      className="brief-weekly-deal-name link-button"
      href={routeHash({ screen: "deals", id: deal.deal_id })}
    >
      {deal.label}
    </AppLink>
  );
}

/** What the week won and lost, at the end of the section's label. */
export function ClosedTotal({ review }: Readonly<{ review: WeeklyReview }>) {
  const t = useT();
  const { locale } = useLocale();
  const pipeline = review.pipeline;
  if (!pipeline) return null;
  return (
    <span className="t-caption t-num">
      {t("brief.report.closedTotal", {
        won: formatMoney(pipeline.won_minor, pipeline.currency, locale),
        lost: formatMoney(pipeline.lost_minor, pipeline.currency, locale),
      })}
    </span>
  );
}

/** One deal of the week: its name, what became of it, and its worth over the
 *  day it happened. */
function DealLine({
  deal,
  said,
  amount,
}: Readonly<{ deal: Deal; said: string | undefined; amount?: string }>) {
  const { locale } = useLocale();
  const recordZone = useCompanyZone();
  const now = useNow(0);
  return (
    <PanelRow>
      <div className="brief-report-deal">
        <DealName deal={deal} />
        <span className="brief-report-deal-said">{said}</span>
        <span className="brief-report-deal-aside">
          {amount && (
            <span className="brief-report-deal-amount t-num">{amount}</span>
          )}
          <time className="t-caption" dateTime={deal.occurred_at}>
            {formatDayMonthNearYear(
              deal.occurred_at,
              locale,
              recordZone,
              new Date(now),
            )}
          </time>
        </span>
      </div>
    </PanelRow>
  );
}

/** The deals the week won and lost, each with its outcome and what it closed at. */
export function ClosedDeals({ deals }: Readonly<{ deals: readonly Deal[] }>) {
  const t = useT();
  const { locale } = useLocale();
  return deals.map((deal) => (
    <DealLine
      key={`${deal.deal_id}-${deal.occurred_at}`}
      deal={deal}
      said={
        deal.outcome === "won"
          ? t("brief.weekly.outcome.won")
          : t("brief.weekly.outcome.lost")
      }
      amount={
        deal.amount_minor_at_close != null && deal.currency_at_close
          ? formatMoney(
              deal.amount_minor_at_close,
              deal.currency_at_close,
              locale,
            )
          : "—"
      }
    />
  ));
}

/** The deals that changed stage without closing, and the stage each reached. */
export function MovedDeals({ deals }: Readonly<{ deals: readonly Deal[] }>) {
  const t = useT();
  return deals.map((deal) => (
    <DealLine
      key={`${deal.deal_id}-${deal.occurred_at}`}
      deal={deal}
      said={
        deal.to_stage_label
          ? `${t("brief.weekly.outcome.moved")} → ${deal.to_stage_label}`
          : undefined
      }
    />
  ));
}
