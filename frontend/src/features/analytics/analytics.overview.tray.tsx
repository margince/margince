// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { UseQueryResult } from "@tanstack/react-query";
import { type ReactNode, useId } from "react";
import { AppLink } from "../../design-system/applink";
import { Heading } from "../../design-system/heading";
import { QueryGate } from "../../design-system/querystates";
import { SparkBars, Sparkline } from "../../design-system/readings";
import { formatAnalyticsNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { ChartTray, leadFigure, type TrayItem } from "./analytics.charttray";
import { BoardChart, drawnChart } from "./analytics.overview.board";
import { metricOf, readingValue } from "./analytics.overview.readings";
import {
  OpenPipelineMeta,
  OpenPipelineNote,
} from "./analytics.overview.salesreadings";
import { drawnRange } from "./analytics.overview.trajectory";
import { chartTitle } from "./reporting.chartlabel";
import type {
  ReportingChart,
  ReportingEvaluation,
  ReportingEvidenceRef,
} from "./reporting.model";
import { useMetricNames } from "./reporting.queries";

type SalesChart = "stage" | "team" | "mix";

// The board's charts behind Sales won, in the tray's order.
const KIND: Record<SalesChart, ReportingChart["kind"]> = {
  stage: "stage_distribution",
  team: "owner_attainment",
  mix: "breakdown",
};

type Evidence = (
  reference: ReportingEvidenceRef,
  from?: ReportingEvaluation,
) => void;

/**
 * The review's charts as a tray of tabs over one chart. The tabs are Sales won
 * through the period, the open pipeline by stage, sales by member, the split.
 * A tab whose chart has nothing to draw is left out. While the chart read is
 * out or failed, its place says so. The figures above it still stand.
 */
export function SalesTray({
  evaluation,
  charts,
  forecastHref,
  trajectory,
  onEvidence,
}: Readonly<{
  evaluation: ReportingEvaluation;
  charts: UseQueryResult<ReportingEvaluation> | undefined;
  forecastHref: string;
  trajectory: ReactNode;
  onEvidence: Evidence;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const metricName = useMetricNames();
  const tab = useChartTab(evaluation);
  const read = charts?.isError ? undefined : charts?.data;
  if (charts && !read)
    return (
      <QueryGate query={charts} pendingLabel={t("analytics.overview.charts")}>
        {() => null}
      </QueryGate>
    );
  const won = metricOf(evaluation, "bookings_won");
  const trend = read?.charts.find((chart) => chart.kind === "bookings_trend");
  const items: TrayItem[] = [
    ...(trajectory
      ? [
          {
            key: "won",
            label: metricName("bookings_won"),
            value:
              won?.coverage.withheld && won.value == null
                ? t("analytics.prospect.withheld")
                : readingValue(won, evaluation, t, locale),
            glyph: trend && (
              <Sparkline
                points={trend.points.map((point) => point.value ?? 0)}
                label={t("analytics.hero.chart.won")}
              />
            ),
            panel: (
              <WonPlot evaluation={evaluation} forecastHref={forecastHref}>
                {trajectory}
              </WonPlot>
            ),
          },
        ]
      : []),
    ...(read
      ? (Object.keys(KIND) as SalesChart[]).flatMap((key) => {
          const item = tab(read, key, onEvidence);
          return item ? [item] : [];
        })
      : []),
  ];
  return <ChartTray items={items} />;
}

// A tab for one of the chart read's charts: its name, the figure that heads
// it, the shape of its bars and the chart itself.
function useChartTab(evaluation: ReportingEvaluation) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const metricName = useMetricNames();
  return (
    read: ReportingEvaluation,
    key: SalesChart,
    onEvidence: Evidence,
  ): TrayItem | undefined => {
    const drawn = drawnChart(read, KIND[key]);
    if (!drawn) return undefined;
    const title = chartTitle(drawn, read, t, metricName);
    const stage = key === "stage";
    const open = metricOf(evaluation, "open_pipeline");
    const count = open?.coverage.eligible_count;
    const figure = stage
      ? {
          value: readingValue(open, evaluation, t, locale),
          detail:
            count == null
              ? undefined
              : plural("analytics.outlook.dealCount", count, {
                  count: formatAnalyticsNumber(count, locale),
                }),
        }
      : leadFigure(drawn, evaluation.context.currency, locale);
    return {
      key,
      label: title,
      ...figure,
      glyph: (
        <SparkBars
          values={drawn.points.map((point) => point.value ?? 0)}
          label={title}
        />
      ),
      panel: (
        <BoardChart
          evaluation={read}
          kind={KIND[key]}
          onEvidence={(reference) => onEvidence(reference, read)}
          section
          meta={
            stage ? <OpenPipelineMeta evaluation={evaluation} /> : undefined
          }
          note={
            stage ? <OpenPipelineNote evaluation={evaluation} /> : undefined
          }
        />
      ),
    };
  };
}

// Sales won through the period: its name, the chart, and its key. On a
// quarter the key leads to Forecast, where the projection is read; the
// records are behind the lead's own door.
function WonPlot({
  evaluation,
  forecastHref,
  children,
}: Readonly<{
  evaluation: ReportingEvaluation;
  forecastHref: string;
  children: ReactNode;
}>) {
  const t = useT();
  const title = useId();
  const forecast = metricOf(evaluation, "forecast_landing");
  const goal =
    !forecast?.coverage.withheld && forecast?.target_comparison?.target != null;
  const quarter = evaluation.selection.period === "this_quarter";
  if (!children) return null;
  return (
    <section className="analytics-hero-plot" aria-labelledby={title}>
      <Heading
        id={title}
        size="small"
        // The tray's other charts title their panels at h2, so this one does.
        as="h2"
        className="analytics-hero-plot-title"
      >
        {t("analytics.hero.chart.won")}
      </Heading>
      {children}
      <footer className="analytics-hero-plot-foot">
        <ul className="analytics-hero-key">
          <li data-mark="line">{t("analytics.hero.key.won")}</li>
          {goal && (
            <>
              <li data-mark="pace">{t("analytics.trajectory.pace")}</li>
              <li data-mark="target">{t("analytics.hero.key.goal")}</li>
            </>
          )}
          {drawnRange(evaluation) && (
            <li data-mark="range">{t("analytics.trajectory.range")}</li>
          )}
        </ul>
        {quarter && (
          <AppLink href={forecastHref}>
            {t("analytics.hero.openForecast")}
          </AppLink>
        )}
      </footer>
    </section>
  );
}
