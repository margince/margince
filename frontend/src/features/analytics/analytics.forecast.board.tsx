// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { AppLink } from "../../design-system/applink";
import { EvidenceReceipt } from "../../design-system/evidencereceipt";
import {
  formatAnalyticsMoney,
  formatAnalyticsNumber,
} from "../../format/format";
import { formatMoneyOrWord } from "../../format/moneyword";
import { type Locale, useT } from "../../i18n";
import { analyticsSectionHref } from "../../lib/analytics.address";
import { currentParams } from "../../lib/urlstate";
import type { TrayItem } from "./analytics.charttray";
import { type AnalyticsScope, writableScope } from "./analytics.context";
import { ForecastAccuracy } from "./analytics.forecast.accuracy";
import {
  AnswerReadings,
  ForecastAnswer,
  ForecastLanding,
  landsAnything,
} from "./analytics.forecast.answer";
import { ForecastCallHistory } from "./analytics.forecast.callhistory";
import { ForecastDeals, openForecastDeals } from "./analytics.forecast.deals";
import { ForecastReview } from "./analytics.forecast.review";
import type { ForecastPeriod } from "./forecast.queries";
import { CallEditorProvider } from "./inputcheck.call";
import { ReportingForecastGraphs } from "./reporting.forecast";

type Readings = components["schemas"]["ForecastReadings"];

/**
 * The Forecast tab in the Analytics grammar. The answer leads beside the
 * checks to clear before a call, its two readings in a row under both. The landing and the quarter's charts share
 * one tray, and the deals, accuracy and receipt close the page.
 */
export function ForecastBoard({
  readings,
  scope,
  period,
  locale,
  onCall,
}: Readonly<{
  readings: Readings;
  scope: AnalyticsScope;
  period: ForecastPeriod;
  locale: Locale;
  // Opens the call editor; absent for a reader who may not call here.
  onCall?: () => void;
}>) {
  const t = useT();
  return (
    <div className="analytics-review">
      <div className="analytics-lead-row-top">
        <section
          className="analytics-lead"
          aria-label={t("analytics.overview.readings")}
        >
          <ForecastAnswer
            readings={readings}
            locale={locale}
            period={period}
            landing={false}
            lead
            callHistory={
              <ForecastCallHistory
                readings={readings}
                period={period}
                locale={locale}
              />
            }
            onOpenDeals={openForecastDeals}
          />
        </section>
        <CallEditorProvider
          editor={
            onCall
              ? {
                  open: onCall,
                  scope: writableScope(scope) ?? { scope_kind: "" },
                  periodStart: readings.period_start ?? "",
                }
              : null
          }
        >
          <ForecastReview scope={scope} />
        </CallEditorProvider>
      </div>
      <AnswerReadings readings={readings} locale={locale} density="plate" />
      <ForecastTray
        readings={readings}
        scope={scope}
        period={period}
        locale={locale}
      />
      <AppLink href={analyticsSectionHref("revenue-by-month", currentParams())}>
        {t("revenue.title")}
      </AppLink>
      <div className="analytics-review-work">
        <ForecastDeals scope={scope} period={period} />
        <div className="analytics-review-stack">
          <ForecastAccuracy />
          <ForecastReceipt readings={readings} locale={locale} />
        </div>
      </div>
    </div>
  );
}

// Where the period lands, ahead of the quarter's own charts in one tray.
function ForecastTray({
  readings,
  scope,
  period,
  locale,
}: Readonly<{
  readings: Readings;
  scope: AnalyticsScope;
  period: ForecastPeriod;
  locale: Locale;
}>) {
  const t = useT();
  const landing: TrayItem[] = landsAnything(readings)
    ? [
        {
          key: "landing",
          label: t("forecast.landingSection"),
          value: formatMoneyOrWord(
            readings.landing?.amount_minor,
            readings.base_currency,
            locale,
            t("format.notForecast"),
            formatAnalyticsMoney,
          ),
          panel: (
            <ForecastLanding
              readings={readings}
              locale={locale}
              period={period}
              density="plate"
              title={t("forecast.landingSection")}
              onOpenDeals={openForecastDeals}
            />
          ),
        },
      ]
    : [];
  return (
    <ReportingForecastGraphs scope={scope} period={period} lead={landing} />
  );
}

// What the figures above count: eligible, priced and dated deals, and those
// left out for a missing rate.
function ForecastReceipt({
  readings,
  locale,
}: Readonly<{ readings: Readings; locale: Locale }>) {
  const t = useT();
  const count = (value: number) => formatAnalyticsNumber(value, locale);
  return (
    <EvidenceReceipt
      title={t("forecast.receipt")}
      counts={[
        {
          key: "eligible",
          term: t("forecast.eligible"),
          value: count(readings.eligible_count),
        },
        {
          key: "priced",
          term: t("forecast.priced"),
          value: count(readings.priced_count),
        },
        {
          key: "confirmed",
          term: t("forecast.confirmed"),
          value: count(readings.confirmed_date_count),
        },
        {
          key: "fx",
          term: t("forecast.fxMissing"),
          value: count(readings.fx_missing_count),
        },
      ]}
    />
  );
}
