// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { UseQueryResult } from "@tanstack/react-query";
import { type ReactNode, useId } from "react";
import { AppLink } from "../../design-system/applink";
import { StatCard } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { Panel } from "../../design-system/panel";
import { QueryGate } from "../../design-system/querystates";
import { SparkBars, Sparkline } from "../../design-system/readings";
import { StatStrip } from "../../design-system/statstrip";
import { formatAnalyticsNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { replaceDial, useUrlParams } from "../../lib/urlstate";
import { BoardChart, drawnChart } from "./analytics.overview.board";
import {
  MetricReading,
  metricOf,
  readingValue,
} from "./analytics.overview.readings";
import {
  OpenPipelineMeta,
  OpenPipelineNote,
} from "./analytics.overview.salesreadings";
import { chartTitle } from "./reporting.chartlabel";
import {
  type ReportingChart,
  type ReportingEvaluation,
  type ReportingEvidenceRef,
  reportingCompactAmount,
} from "./reporting.model";
import { useMetricNames } from "./reporting.queries";

/** Which reading the review's chart shows. */
export type TrayChart = "won" | "stage" | "team" | "mix";

const TRAY_CHARTS: readonly TrayChart[] = ["won", "stage", "team", "mix"];
const KIND: Record<Exclude<TrayChart, "won">, ReportingChart["kind"]> = {
  stage: "stage_distribution",
  team: "owner_attainment",
  mix: "breakdown",
};
// The shown tab is in the address, so Back from a door at the chart's foot
// returns to the same tab.
const CHART_DIAL = "chart";

type Evidence = (
  reference: ReportingEvidenceRef,
  from?: ReportingEvaluation,
) => void;

/**
 * The review's readings as a tray of tabs over one chart: Sales won through
 * the period, the open pipeline by stage, sales by team member and the
 * breakdown. A tab whose chart has nothing to draw is left out, and while the
 * chart read is out Sales won stands alone.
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
  const [params] = useUrlParams();
  const read = charts?.isError ? undefined : charts?.data;
  const drawn = TRAY_CHARTS.filter((tab) =>
    tab === "won" ? Boolean(trajectory) : read && drawnChart(read, KIND[tab]),
  );
  const shown =
    drawn.find((tab) => tab === params.get(CHART_DIAL)) ?? drawn[0] ?? "won";
  const tab = (chart: TrayChart) => ({
    pressed: shown === chart,
    onShow: () => replaceDial(CHART_DIAL, chart === "won" ? undefined : chart),
  });
  // While the chart read is out, or when it failed, its place says so and
  // the figures above it stand.
  if (charts && !read)
    return (
      <QueryGate query={charts} pendingLabel={t("analytics.overview.charts")}>
        {() => null}
      </QueryGate>
    );
  if (drawn.length === 0) return null;
  const trend = read?.charts.find((chart) => chart.kind === "bookings_trend");
  return (
    <>
      <StatStrip label={t("analytics.overview.chartTabs")} density="tray">
        {trajectory && (
          <MetricReading
            narrow="stack"
            evaluation={evaluation}
            id="bookings_won"
            chart={tab("won")}
            glyph={
              trend && (
                <Sparkline
                  points={trend.points.map((point) => point.value ?? 0)}
                  label={t("analytics.hero.chart.won")}
                />
              )
            }
            onEvidence={onEvidence}
          />
        )}
        {read &&
          drawn
            .filter((chart) => chart !== "won")
            .map((chart) => (
              <ChartReading
                key={chart}
                evaluation={evaluation}
                read={read}
                chart={chart}
                tab={tab(chart)}
              />
            ))}
      </StatStrip>
      <Panel className="analytics-tray-surface">
        {shown === "won" || !read ? (
          <WonPlot evaluation={evaluation} forecastHref={forecastHref}>
            {trajectory}
          </WonPlot>
        ) : (
          <BoardChart
            evaluation={read}
            kind={KIND[shown]}
            onEvidence={(reference) => onEvidence(reference, read)}
            section
            meta={
              shown === "stage" ? (
                <OpenPipelineMeta evaluation={evaluation} />
              ) : undefined
            }
            note={
              shown === "stage" ? (
                <OpenPipelineNote evaluation={evaluation} />
              ) : undefined
            }
          />
        )}
      </Panel>
    </>
  );
}

// A tab for one of the chart read's charts: its name, the figure that heads
// it and the shape of its bars.
function ChartReading({
  evaluation,
  read,
  chart,
  tab,
}: Readonly<{
  evaluation: ReportingEvaluation;
  read: ReportingEvaluation;
  chart: Exclude<TrayChart, "won">;
  tab: Readonly<{ pressed: boolean; onShow: () => void }>;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const metricName = useMetricNames();
  const drawn = drawnChart(read, KIND[chart]);
  if (!drawn) return null;
  const { currency } = evaluation.context;
  const bars = drawn.points.map((point) => point.value ?? 0);
  const lead = drawn.points.reduce<(typeof drawn.points)[number] | undefined>(
    (best, point) =>
      (point.value ?? 0) > (best?.value ?? Number.NEGATIVE_INFINITY)
        ? point
        : best,
    undefined,
  );
  const open = metricOf(evaluation, "open_pipeline");
  const count = open?.coverage.eligible_count;
  const reading =
    chart === "stage"
      ? {
          value: readingValue(open, evaluation, t, locale),
          detail:
            count == null
              ? undefined
              : plural("analytics.outlook.dealCount", count, {
                  count: formatAnalyticsNumber(count, locale),
                }),
        }
      : {
          value: lead?.label ?? "—",
          detail: lead
            ? reportingCompactAmount(
                lead.value ?? undefined,
                drawn.unit,
                currency,
                locale,
              )
            : undefined,
        };
  const title = chartTitle(drawn, read, t, metricName);
  return (
    <StatCard
      narrow="stack"
      label={title}
      value={reading.value}
      detail={reading.detail}
      opens="chart"
      pressed={tab.pressed}
      onOpen={tab.onShow}
      glyph={<SparkBars values={bars} label={title} />}
    />
  );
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
      <Heading id={title} size="small" className="analytics-hero-plot-title">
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
          {quarter && (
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
