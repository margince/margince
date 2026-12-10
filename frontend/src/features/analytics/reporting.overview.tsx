import { type ReactNode, useState } from "react";
import type { components } from "../../api/schema";
import { Button, EmptyState, OverflowMenu } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { FilterBar } from "../../design-system/filterbar";
import { QueryGate } from "../../design-system/querystates";
import { todayIn } from "../../format/calendarday";
import { useLocale, useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { useCompanyZone } from "../../lib/companyzone";
import { usePipelines } from "../../lib/pipelines.queries";
import { problemCodeOf } from "../../lib/problem";
import { replaceDial, useUrlParams } from "../../lib/urlstate";
import {
  customInterval,
  useOverviewFilters,
  validDateRange,
} from "./reporting.selection";

export {
  customInterval,
  useOverviewFilters,
  validDateRange,
} from "./reporting.selection";

import { AnalyticsAttention } from "./analytics.attention";
import { type AnalyticsScope, scopeKey } from "./analytics.context";
import { ReportingEvidenceDrawer } from "./analytics.drawers";
import { periodCaption } from "./analytics.period";
import { ReportingCharts } from "./reporting.charts";
import { CustomReportDrawer } from "./reporting.custombuilder";
import { applyDimensions } from "./reporting.dimensions";
import { useSelectionEvidence } from "./reporting.evidenceselection";
import { useReportingExport } from "./reporting.export";
import { ReportingFilters } from "./reporting.filters";
import type {
  ReportingEvaluation,
  ReportingSelection,
} from "./reporting.model";
import {
  useReportingCatalog,
  useReportingEvaluation,
  useReportingFramework,
} from "./reporting.queries";
import { SaveReportingDialog } from "./reporting.save";
import {
  type ReportingView,
  VIEW_SHAPE,
  viewRequest,
  workflowMetrics,
} from "./reporting.views";

type Catalog = components["schemas"]["ReportingCatalog"];

// Draws the empty-scope notice from the population flag of the answer beside it.
type EmptyNotice = (holdsDeals: boolean | undefined) => ReactNode;

// One view of Performance: the tab that opened it names which. The catalog and
// the pipelines are read under the keys every other surface shares, so a tab
// change asks the server for the evaluation alone.
export function ReportingOverview({
  view,
  scope,
  scopeControl,
  emptyNotice,
}: Readonly<{
  view: ReportingView;
  scope: AnalyticsScope;
  scopeControl?: ReactNode;
  emptyNotice?: EmptyNotice;
}>) {
  const t = useT();
  const catalog = useReportingCatalog();
  // Only deal figures take a pipeline, so the other views never wait on one.
  const dealFilters = VIEW_SHAPE[view].dealFilters;
  const pipelines = usePipelines(dealFilters);
  const body = (
    catalog: Catalog,
    pipelines: readonly components["schemas"]["Pipeline"][],
  ) => (
    <OverviewBody
      view={view}
      scope={scope}
      scopeControl={scopeControl}
      emptyNotice={emptyNotice}
      catalog={catalog}
      pipelines={pipelines}
    />
  );
  return (
    <QueryGate query={catalog} pendingLabel={t("reporting.performance")}>
      {(catalog) =>
        dealFilters ? (
          <QueryGate query={pipelines} pendingLabel={t("reporting.pipeline")}>
            {(pipelines) => body(catalog, pipelines)}
          </QueryGate>
        ) : (
          body(catalog, [])
        )
      }
    </QueryGate>
  );
}

function NothingToShow({
  noViews,
  noDates,
}: Readonly<{ noViews: boolean; noDates: boolean }>) {
  const t = useT();
  if (noViews) return <EmptyState>{t("reporting.noViews")}</EmptyState>;
  if (noDates) return <EmptyState>{t("reporting.chooseDates")}</EmptyState>;
  return null;
}

// One filled verb; export and customize wait one click away under ⋯. An
// export failure shows beside the menu, which closes on the press.
function OverviewVerbs({
  evaluation,
  ready,
  canSave,
  onCustomize,
  onSave,
}: Readonly<{
  evaluation: ReportingEvaluation;
  ready: boolean;
  canSave: boolean;
  onCustomize: () => void;
  onSave: () => void;
}>) {
  const t = useT();
  const exporting = useReportingExport({ evaluation });
  return (
    <>
      <OverflowMenu label={t("list.headActions")} glyphs="action">
        {exporting.button}
        {canSave && (
          <Button action="edit" onClick={onCustomize} disabled={!ready}>
            {t("reporting.customize")}
          </Button>
        )}
      </OverflowMenu>
      {exporting.failure}
      {canSave && (
        <Button onClick={onSave} disabled={!ready}>
          {t("reporting.save")}
        </Button>
      )}
    </>
  );
}

// Before the first read there is nothing to export; Save waits on it too.
function OverviewVerbsBefore({
  canSave,
  onCustomize,
}: Readonly<{ canSave: boolean; onCustomize: () => void }>) {
  const t = useT();
  if (!canSave) return null;
  return (
    <>
      <OverflowMenu label={t("list.headActions")} glyphs="action">
        <Button action="edit" onClick={onCustomize} disabled>
          {t("reporting.customize")}
        </Button>
      </OverflowMenu>
      <Button disabled>{t("reporting.save")}</Button>
    </>
  );
}

function OverviewBody({
  view,
  scope,
  scopeControl,
  emptyNotice,
  catalog,
  pipelines,
}: Readonly<{
  view: ReportingView;
  scope: AnalyticsScope;
  scopeControl?: ReactNode;
  emptyNotice?: EmptyNotice;
  catalog: Catalog;
  pipelines: readonly components["schemas"]["Pipeline"][];
}>) {
  const t = useT();
  const zone = useCompanyZone();
  const { locale } = useLocale();
  const {
    start,
    end,
    setStart,
    setEnd,
    period,
    setPeriod,
    pipelineId,
    setPipelineId,
    targetBasis,
    setTargetBasis,
    closeWindow,
    setCloseWindow,
    dimensions,
    setDimensions,
  } = useOverviewFilters(pipelines);
  const canSave = useCanWrite("report_definition", "create");
  const [saving, setSaving] = useState(false);
  const [customizing, setCustomizing] = useState(false);
  const shape = VIEW_SHAPE[view];
  const framework = useReportingFramework(view === "sdr");
  const [params] = useUrlParams();
  const requested = viewRequest(view, catalog, period);
  const metrics = defaultDetailMetrics(
    view,
    requested.metrics,
    framework.data?.definition.template,
    params.has("metrics"),
  );
  const blocks = requested.blocks.filter((block) =>
    catalog.metrics.some(
      (definition) =>
        metrics.includes(definition.id) && definition.blocks.includes(block),
    ),
  );
  const selection: ReportingSelection = {
    scope: { kind: scope.kind, id: scope.id ?? undefined, label: scope.label },
    pipeline_id: shape.dealFilters ? pipelineId || undefined : undefined,
    period,
    interval: customInterval(period, start, end, zone),
    target_basis: targetBasis,
    // The contract asks for a close window on every selection. Only deal
    // figures read it, so other views keep the default and never the address's.
    close_window: shape.closeWindow ? closeWindow : "all_open",
    ...(shape.dealFilters ? dimensions : {}),
    metrics,
    blocks,
  };
  const validDates = validDateRange(period, start, end, todayIn(zone));
  // A seat whose catalog holds none of the view's metrics has nothing to ask.
  const validPeriod = canEvaluateDetail(
    validDates,
    metrics.length,
    view,
    framework.isPending,
    framework.isError,
  );
  const query = useReportingEvaluation(selection, validPeriod);
  const contextKey = JSON.stringify(selection);
  const { evidence, openEvidence, closeEvidence } =
    useSelectionEvidence(contextKey);
  const invalidSelection =
    problemCodeOf(query.error) === "reporting_interval_invalid";
  return (
    <>
      <FrameworkRetry view={view} query={framework} />
      <FilterBar
        label={t("analytics.filters")}
        quiet
        labels="inside"
        actions={
          query.data ? (
            <OverviewVerbs
              evaluation={query.data}
              ready={query.isSuccess}
              canSave={canSave}
              onCustomize={() => setCustomizing(true)}
              onSave={() => setSaving(true)}
            />
          ) : (
            <OverviewVerbsBefore
              canSave={canSave}
              onCustomize={() => setCustomizing(true)}
            />
          )
        }
        caption={validDates ? periodCaption(query.data, locale, t) : undefined}
      >
        {scopeControl}
        <ReportingFilters
          selection={selection}
          showScope={false}
          showCloseWindow={shape.closeWindow}
          showPipeline={shape.dealFilters}
          showDimensions={shape.dealFilters && "folded"}
          showTargets={false}
          dates={{
            from: start,
            through: end,
            onChange: (from, through) => {
              setStart(from);
              setEnd(through);
            },
          }}
          onChange={(next) => {
            if (next.period !== period) {
              setPeriod(next.period);
              setTargetBasis(
                next.period === "this_quarter" ? "fiscal_quarter" : "month",
              );
            }
            if (shape.dealFilters && next.pipeline_id !== selection.pipeline_id)
              setPipelineId(next.pipeline_id ?? "");
            if (next.target_basis !== targetBasis)
              setTargetBasis(next.target_basis);
            if (next.close_window !== closeWindow)
              setCloseWindow(next.close_window);
            if (shape.dealFilters)
              applyDimensions({ dimensions, setDimensions }, next);
          }}
        />
      </FilterBar>
      <NothingToShow noViews={metrics.length === 0} noDates={!validDates} />
      {invalidSelection && <ErrorLine error={query.error} />}
      {/* Its sources are its own, so a failed or unasked evaluation does not
          take the list down with it. */}
      {view === "sales" && (!validPeriod || query.isError) && (
        <AnalyticsAttention scope={scope} />
      )}
      {validPeriod && !invalidSelection && (
        <QueryGate query={query} pendingLabel={t("reporting.performance")}>
          {(evaluation) => (
            <>
              {emptyNotice?.(evaluation.context.scope_holds_deals)}
              <ReportingCharts
                evaluation={evaluation}
                board
                afterSummary={
                  view === "sales" ? (
                    <AnalyticsAttention scope={scope} />
                  ) : undefined
                }
                onEvidence={openEvidence}
                onApplySelection={(next) => {
                  // The server named the selection; the page only moves its
                  // dials to it.
                  if (next.period !== period) setPeriod(next.period);
                  if (next.pipeline_id !== selection.pipeline_id)
                    setPipelineId(next.pipeline_id ?? "");
                  if (scopeKey(next.scope) !== scopeKey(scope))
                    replaceDial("scope", scopeKey(next.scope));
                }}
              />
              {evidence && (
                <ReportingEvidenceDrawer
                  key={`${contextKey}:${JSON.stringify(evidence)}`}
                  evaluation={evaluation}
                  reference={evidence}
                  onClose={closeEvidence}
                />
              )}
              {customizing && (
                <CustomReportDrawer
                  initial={evaluation.selection}
                  onClose={() => setCustomizing(false)}
                />
              )}
              {saving && (
                <SaveReportingDialog
                  selection={evaluation.selection}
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
              )}
            </>
          )}
        </QueryGate>
      )}
    </>
  );
}

function defaultDetailMetrics(
  view: ReportingView,
  metrics: ReportingSelection["metrics"],
  template: string | undefined,
  explicit: boolean,
) {
  if (view !== "sdr" || !template || explicit) return metrics;
  return workflowMetrics(metrics, template).filter(
    (id) => id !== "leads_promoted" && id !== "leads_awaiting_response",
  );
}

function detailFrameworkReady(
  view: ReportingView,
  pending: boolean,
  failed: boolean,
): boolean {
  return view !== "sdr" || (!pending && !failed);
}

function canEvaluateDetail(
  valid: boolean,
  count: number,
  view: ReportingView,
  pending: boolean,
  failed: boolean,
) {
  return valid && count > 0 && detailFrameworkReady(view, pending, failed);
}

function FrameworkRetry({
  view,
  query,
}: Readonly<{
  view: ReportingView;
  query: ReturnType<typeof useReportingFramework>;
}>) {
  const t = useT();
  if (view !== "sdr" || !query.isError) return null;
  return (
    <ErrorLine
      error={query.error}
      actions={
        <Button onClick={() => void query.refetch()}>
          {t("common.retry")}
        </Button>
      }
    />
  );
}
