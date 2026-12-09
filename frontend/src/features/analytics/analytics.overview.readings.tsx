// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, Suspense, useState } from "react";
import { AppLink } from "../../design-system/applink";
import { Button, StatCard } from "../../design-system/atoms";
import { CardBoundary } from "../../design-system/cardboundary";
import { type Locale, type Translator, useLocale, useT } from "../../i18n";
import { lazy } from "../../i18n/lazy";
import { analyticsSectionHref } from "../../lib/analytics.address";
import { useCanWrite } from "../../lib/capability";
import { scopeDials } from "./analytics.overview.context";
import {
  type ReportingEvaluation,
  type ReportingEvidenceRef,
  type ReportingSelection,
  reportingCompactAmount,
  reportingMoneyUnit,
} from "./reporting.model";
import { useMetricNames } from "./reporting.queries";

const SaveReportingDialog = lazy(
  async () => ({
    default: (await import("./reporting.save")).SaveReportingDialog,
  }),
  "complete",
  CardBoundary,
);

type Metric = ReportingEvaluation["metrics"][number];

export function metricOf(
  evaluation: ReportingEvaluation,
  id: Metric["id"],
): Metric | undefined {
  return evaluation.metrics.find((metric) => metric.id === id);
}

/**
 * The running sales trend the quarter's chart is drawn from, when it can be.
 * A quarter with nothing won yet still draws its line at zero.
 */
export function drawableTrend(charts: ReportingEvaluation) {
  const trend = charts.charts.find((chart) => chart.kind === "bookings_trend");
  const status = trend?.coverage.status;
  return status === "ok" || status === "no_data" ? trend : undefined;
}

// A count or a sum over no records is a measured zero. A median over none is
// no figure at all, and says so.
function measuredZero(metric: Metric, currency: string): boolean {
  return (
    metric.coverage.status === "no_data" &&
    (metric.unit === "count" || reportingMoneyUnit(metric.unit, currency))
  );
}

/** A metric's figure as a reading shows it, or the word for why there is none. */
export function readingValue(
  metric: Metric | undefined,
  evaluation: ReportingEvaluation,
  t: Translator,
  locale: Locale,
): string {
  if (!metric) return t("analytics.readingUnavailable");
  const { currency } = evaluation.context;
  const value =
    metric.value ?? (measuredZero(metric, currency) ? 0 : undefined);
  if (value == null) return t(`reporting.status.${metric.coverage.status}`);
  return reportingCompactAmount(value, metric.unit, currency, locale);
}

/**
 * One headline metric as a reading. The card opens the shared evidence for it.
 * That is the records behind a figure, or the empty population behind a
 * measured zero, or why a failed or hidden figure has none.
 */
export function MetricReading({
  evaluation,
  id,
  label,
  detail,
  basis,
  narrow = "row",
  chart,
  glyph,
  onEvidence,
}: Readonly<{
  evaluation: ReportingEvaluation;
  id: Metric["id"];
  label?: string;
  detail?: ReactNode;
  // What the figure rests on, folded behind its receipt.
  basis?: ReactNode;
  narrow?: Parameters<typeof StatCard>[0]["narrow"];
  // A reading that heads a chart shows itself there; its records open from
  // the chart's foot instead.
  chart?: ChartTab;
  glyph?: ReactNode;
  onEvidence: (reference: ReportingEvidenceRef) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const metricName = useMetricNames();
  const metric = metricOf(evaluation, id);
  // A figure hidden whole says so; one with a value hides only a part.
  const hidden = metric?.coverage.withheld && metric.value == null;
  return (
    <StatCard
      narrow={narrow}
      label={label ?? metricName(id)}
      basis={basis}
      value={
        hidden
          ? t("analytics.prospect.withheld")
          : readingValue(metric, evaluation, t, locale)
      }
      detail={
        <>
          {detail}
          {metric?.coverage.withheld && !hidden && (
            <span>{t("analytics.overview.partlyHidden")}</span>
          )}
          {/* What a partial figure leaves out is said beside it, not behind
              a hover. */}
          {metric?.coverage.status !== "ok" && metric?.coverage.reason && (
            <span>{metric.coverage.reason}</span>
          )}
        </>
      }
      opens={chart ? "chart" : "records"}
      pressed={chart?.pressed}
      glyph={glyph}
      onOpen={
        chart
          ? chart.onShow
          : metric
            ? () => onEvidence(metric.evidence)
            : undefined
      }
    />
  );
}

/** A reading in a row that heads a chart: whether it is shown, and the press. */
export type ChartTab = Readonly<{ pressed: boolean; onShow: () => void }>;

/**
 * Save view and Report templates, the same pair on every view. Saving keeps
 * the view's selection, charts included, as a report the editor can revise.
 * The templates open for the view's own `scope`.
 */
export function OverviewSaveActions({
  selection,
  scope,
}: Readonly<{ selection: ReportingSelection | undefined; scope: string }>) {
  const t = useT();
  const canSave = useCanWrite("report_definition", "create");
  const [saving, setSaving] = useState(false);
  return (
    <>
      {canSave && (
        <Button onClick={() => setSaving(true)} disabled={!selection}>
          {t("analytics.overview.saveView")}
        </Button>
      )}
      <AppLink
        className="btn btn-ghost"
        href={analyticsSectionHref("reports", scopeDials(scope))}
      >
        {t("analytics.overview.templates")}
      </AppLink>
      {saving && selection && (
        <Suspense fallback={null}>
          <SaveReportingDialog
            selection={selection}
            note={t("analytics.overview.saveViewNote")}
            onClose={() => setSaving(false)}
            onSaved={(report, from) => {
              setSaving(false);
              from.navigate({
                screen: "analytics",
                id: "reports",
                id2: report.id,
              });
            }}
          />
        </Suspense>
      )}
    </>
  );
}
