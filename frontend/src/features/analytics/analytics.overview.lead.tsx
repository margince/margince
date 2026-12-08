// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId } from "react";
import { Badge, Button } from "../../design-system/atoms";
import { Meter } from "../../design-system/readings";
import { formatAnalyticsNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import { metricOf, readingValue } from "./analytics.overview.readings";
import {
  type ReportingEvaluation,
  type ReportingEvidenceRef,
  reportingCompactAmount,
} from "./reporting.model";
import { useMetricNames } from "./reporting.queries";

/**
 * The review's lead: Sales won at display size and its share of the goal. One
 * bar sets won inside Won + Likely against the goal, and the figures that
 * qualify it follow. Every amount and share is the server's.
 */
export function SalesLead({
  evaluation,
  aside,
  facts,
  figures,
  onEvidence,
}: Readonly<{
  evaluation: ReportingEvaluation;
  // The goal line under the figure (`HeroAside`).
  aside: ReactNode;
  // What Sales won rests on, beside the goal line (`HeroFacts`).
  facts: ReactNode;
  // The figures that qualify Sales won, as a plate.
  figures: ReactNode;
  onEvidence: (reference: ReportingEvidenceRef) => void;
}>) {
  const t = useT();
  const labelId = useId();
  const metricName = useMetricNames();
  const won = metricOf(evaluation, "bookings_won");
  const hidden = won?.coverage.withheld && won.value == null;
  return (
    <section
      className="analytics-lead"
      aria-label={t("analytics.overview.readings")}
    >
      <p className="analytics-lead-label" id={labelId}>
        {metricName("bookings_won")}
      </p>
      <LeadFigure evaluation={evaluation} />
      <LeadMeter evaluation={evaluation} />
      <div className="analytics-lead-aside t-caption">
        {aside}
        {facts}
        {won && !hidden && (
          <Button
            variant="link"
            aria-describedby={labelId}
            onClick={() => onEvidence(won.evidence)}
          >
            {t("reporting.viewRecords")}
          </Button>
        )}
      </div>
      {won && !hidden && <LeadCoverage coverage={won.coverage} />}
      {figures}
    </section>
  );
}

// The comparison the lead draws against, unless the forecast is withheld.
function comparisonOf(evaluation: ReportingEvaluation) {
  const forecast = metricOf(evaluation, "forecast_landing");
  return forecast?.coverage.withheld ? undefined : forecast?.target_comparison;
}

// Sales won at display size, with its share of the goal as a badge.
function LeadFigure({
  evaluation,
}: Readonly<{ evaluation: ReportingEvaluation }>) {
  const t = useT();
  const { locale } = useLocale();
  const won = metricOf(evaluation, "bookings_won");
  const hidden = won?.coverage.withheld && won.value == null;
  // The share is the server's, and only when it measures the same goal.
  const percent =
    won?.attainment != null && won.target === comparisonOf(evaluation)?.target
      ? won.attainment
      : undefined;
  return (
    <p className="analytics-lead-row">
      <span className="analytics-lead-figure">
        {hidden
          ? t("analytics.prospect.withheld")
          : readingValue(won, evaluation, t, locale)}
      </span>
      {percent != null && (
        <Badge job="status" tone={percent >= 100 ? "success" : "default"}>
          {t("analytics.lead.share", {
            percent: formatAnalyticsNumber(Math.round(percent), locale),
          })}
        </Badge>
      )}
    </p>
  );
}

// Won as the solid head of Won + Likely, against the goal.
function LeadMeter({
  evaluation,
}: Readonly<{ evaluation: ReportingEvaluation }>) {
  const t = useT();
  const { locale } = useLocale();
  const comparison = comparisonOf(evaluation);
  if (
    (comparison?.status !== "compared" &&
      comparison?.status !== "target_reached") ||
    comparison.won == null ||
    !comparison.target
  )
    return null;
  const { currency } = evaluation.context;
  const money = (value: number | undefined) =>
    reportingCompactAmount(value, currency, currency, locale);
  const { won, target } = comparison;
  const landing = comparison.landing ?? won;
  const figures = {
    won: money(won),
    landing: money(landing),
    target: money(target),
  };
  // Past the goal the fill stops at the track's end. Both marks are capped
  // there, so Won keeps its true share of the goal.
  return (
    <Meter
      value={Math.min(landing, target)}
      part={Math.min(won, target)}
      max={target}
      label={
        comparison.basis
          ? t("analytics.lead.meter", {
              ...figures,
              basis: t(`reporting.compare.basis.${comparison.basis}`),
            })
          : t("analytics.lead.meterUnknown", figures)
      }
    />
  );
}

// What a partial figure leaves out, said beside it rather than behind a hover.
function LeadCoverage({
  coverage,
}: Readonly<{
  coverage: ReportingEvaluation["metrics"][number]["coverage"];
}>) {
  const t = useT();
  const reason = coverage.status !== "ok" ? coverage.reason : undefined;
  if (!coverage.withheld && !reason) return null;
  return (
    <p className="analytics-lead-facts t-caption">
      {coverage.withheld && <span>{t("analytics.overview.partlyHidden")}</span>}
      {reason && <span>{reason}</span>}
    </p>
  );
}
