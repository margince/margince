import { useQuery } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { api } from "../../api/client";
import { Field } from "../../design-system/atoms";
import { createPortalSlot, SlotFill } from "../../design-system/portalslot";
import { QueryGate } from "../../design-system/querystates";
import { Select } from "../../design-system/select";
import { formatDateTime } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import { useCan } from "../../lib/capability";
import { unwrap } from "../../lib/problem";
import { ChartTray, type TrayItem } from "./analytics.charttray";
import type { AnalyticsScope } from "./analytics.context";
import { ReportingEvidenceDrawer } from "./analytics.drawers";
import { ForecastShareActions } from "./analytics.share";
import type { ForecastPeriod } from "./forecast.queries";
import { pageCharts, ReportingCharts, useChartTabs } from "./reporting.charts";
import { useSelectionEvidence } from "./reporting.evidenceselection";
import { MetricsTable } from "./reporting.metricstable";
import {
  type ReportingEvaluation,
  type ReportingEvidenceRef,
  type ReportingSelection,
  reportingQuery,
} from "./reporting.model";
import { MetricLabels, useReportingCatalog } from "./reporting.queries";

/**
 * The current quarter's open pipeline read behind the forecast's graphs. The
 * page's tab names its figure through the same key, so the two share a read.
 */
function useForecastGraphs(scope: AnalyticsScope) {
  const showCharts = useCan("report_definition", "read");
  const selection: ReportingSelection = {
    scope: { ...scope, id: scope.id ?? undefined },
    period: "this_quarter",
    target_basis: "fiscal_quarter",
    close_window: "fiscal_quarter",
    metrics: ["open_pipeline"],
    blocks: ["pipeline_movement"],
  };
  const query = useQuery({
    queryKey: ["reporting-forecast", selection],
    enabled: showCharts,
    queryFn: async () => {
      return unwrap(
        await api.GET("/analytics/evaluate", {
          params: { query: reportingQuery(selection) },
        }),
      );
    },
  });
  return { showCharts, selection, query };
}

/** Where the forecast's share controls stand: the tab's dial row. */
export const ForecastShareSlot = createPortalSlot();

export function ReportingForecastGraphs({
  scope,
  period = "quarter",
  lead,
}: Readonly<{
  scope: AnalyticsScope;
  // The period the page around them reads. The cards and a share always read
  // the current quarter, so any other period is said, not hidden.
  period?: ForecastPeriod;
  // Tabs the page puts first in one tray with these charts. Given, the charts
  // are that tray's tabs rather than cards of their own.
  lead?: readonly TrayItem[];
}>) {
  const t = useT();
  const { showCharts, selection, query } = useForecastGraphs(scope);
  const [snapshot, setSnapshot] = useState("latest");
  const { evidence, openEvidence, closeEvidence } = useSelectionEvidence(
    JSON.stringify(selection),
  );
  const evaluated = showCharts ? query.data : undefined;
  const openClosing = t("analytics.overview.openClosing");
  const labels = useMemo(() => ({ open_pipeline: openClosing }), [openClosing]);
  const quarter = period === "quarter";
  return (
    <div className="reporting-results">
      {/* The snapshot and the verbs that share it, as one row: the choice only
          means something to the share beside it. The tab's dial row holds it. */}
      <SlotFill
        slot={ForecastShareSlot}
        className="reporting-toolbar reporting-share-bar"
      >
        {quarter && evaluated?.charts.some((chart) => chart.snapshot_id) && (
          <SnapshotPicker
            evaluation={evaluated}
            value={snapshot}
            onChange={setSnapshot}
          />
        )}
        <ForecastShareActions
          target="forecast"
          scope={scope}
          snapshotId={
            evaluated?.charts.find(
              (chart) => chart.kind === "pipeline_movement",
            )?.[snapshot === "opening" ? "opening_snapshot_id" : "snapshot_id"]
          }
          shareRefusal={quarter ? undefined : t("analytics.share.quarterOnly")}
        />
      </SlotFill>
      {showCharts && !quarter && (
        <p className="t-caption">{t("forecast.quarterCards")}</p>
      )}
      {/* The landing reads apart from the charts, so it never waits on them. */}
      {lead && (!showCharts || !query.isSuccess) && <ChartTray items={lead} />}
      {showCharts && (
        <MetricLabels.Provider value={labels}>
          <QueryGate
            query={query}
            pendingLabel={t("reporting.forecast_support")}
          >
            {(evaluation) => (
              <>
                {lead ? (
                  <ChartsAsTabs
                    lead={lead}
                    evaluation={evaluation}
                    onEvidence={openEvidence}
                  />
                ) : (
                  <ReportingCharts
                    evaluation={evaluation}
                    onEvidence={openEvidence}
                  />
                )}
                {evidence && (
                  <ReportingEvidenceDrawer
                    key={JSON.stringify(evidence)}
                    evaluation={evaluation}
                    reference={evidence}
                    onClose={closeEvidence}
                  />
                )}
              </>
            )}
          </QueryGate>
        </MetricLabels.Provider>
      )}
    </div>
  );
}

// The quarter's charts after the page's own tabs, and every figure below.
function ChartsAsTabs({
  lead,
  evaluation,
  onEvidence,
}: Readonly<{
  lead: readonly TrayItem[];
  evaluation: ReportingEvaluation;
  onEvidence: (reference: ReportingEvidenceRef) => void;
}>) {
  const t = useT();
  const tabs = useChartTabs(evaluation, pageCharts(evaluation), onEvidence);
  // The table names each metric from the catalog; the tray does not wait on it.
  const catalog = useReportingCatalog();
  return (
    <>
      <ChartTray items={[...lead, ...tabs]} />
      <QueryGate query={catalog} pendingLabel={t("reporting.metrics")}>
        {() => <MetricsTable evaluation={evaluation} onEvidence={onEvidence} />}
      </QueryGate>
    </>
  );
}

function SnapshotPicker({
  evaluation,
  value,
  onChange,
}: Readonly<{
  evaluation: ReportingEvaluation;
  value: string;
  onChange: (value: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const { timezone } = evaluation.context;
  return (
    <Field label={t("reporting.shareSnapshot")}>
      {(field) => (
        <Select
          {...field}
          value={value}
          onChange={onChange}
          options={evaluation.charts
            .filter((chart) => chart.kind === "pipeline_movement")
            .flatMap((chart) => [
              {
                value: "latest",
                label: chart.state_at
                  ? formatDateTime(chart.state_at, locale, timezone)
                  : t("reporting.live"),
              },
              ...(chart.opening_snapshot_id && chart.interval
                ? [
                    {
                      value: "opening",
                      label: formatDateTime(
                        chart.interval.start_at,
                        locale,
                        timezone,
                      ),
                    },
                  ]
                : []),
            ])}
        />
      )}
    </Field>
  );
}
