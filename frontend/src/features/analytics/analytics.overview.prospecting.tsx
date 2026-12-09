// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { UseQueryResult } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { Suspense } from "react";
import type { components } from "../../api/schema";
import { AppLink } from "../../design-system/applink";
import { EmptyState, PendingBody } from "../../design-system/atoms";
import { Disclosure } from "../../design-system/disclosure";
import { ErrorLine } from "../../design-system/errorline";
import { Panel, PanelBody } from "../../design-system/panel";
import { QueryGate } from "../../design-system/querystates";
import { SurfaceState } from "../../design-system/surfacestate";
import { todayIn } from "../../format/calendarday";
import { useLocale, useT } from "../../i18n";
import { analyticsSectionHref } from "../../lib/analytics.address";
import { useCan, useCanWrite } from "../../lib/capability";
import { useCompanyZone } from "../../lib/companyzone";
import { problemCodeOf } from "../../lib/problem";
import { AnalyticsBoard, AnalyticsSheet } from "./analytics.board";
import { scopeKey } from "./analytics.context";
import { ReportingEvidenceDrawer } from "./analytics.drawers";
import { useSdrSummary, WaitingOnOthers } from "./analytics.outcomes.sdr";
import { DoNext } from "./analytics.overview.donext";
import { OverviewHead } from "./analytics.overview.head";
import { MonthlyTargets } from "./analytics.overview.monthly";
import { useOverviewNavigation } from "./analytics.overview.navigation";
import {
  ProspectingReadings,
  ProspectingResults,
} from "./analytics.overview.prospectinghero";
import {
  type ProspectingOutcome,
  useProspectingWeeks,
} from "./analytics.overview.prospectingweeks.queries";
import {
  OVERVIEW_DEFAULT_PERIOD,
  prospectingQuestion,
  prospectingScope,
  prospectingTemplate,
} from "./analytics.overview.questions";
import { OverviewSaveActions } from "./analytics.overview.readings";
import { OverviewViewMenu } from "./analytics.overview.viewmenu";
import {
  AssessmentPanel,
  HandoffCohort,
  OutcomeHistory,
  UpcomingMeetings,
} from "./analytics.overview.work";
import { periodCaption } from "./analytics.period";
import { useSelectionEvidence } from "./reporting.evidenceselection";
import { ReportingFilters } from "./reporting.filters";
import type {
  ReportingEvaluation,
  ReportingEvidenceRef,
} from "./reporting.model";
import { useReportingEvaluation } from "./reporting.queries";
import { useOverviewFilters, validDateRange } from "./reporting.selection";

type Catalog = components["schemas"]["ReportingCatalog"];
type AnalyticsContext = components["schemas"]["AnalyticsContext"];
type Framework = components["schemas"]["ReportingFramework"];
type Workflow = "handoff" | "qualification";
// Which outcome counts is known from the framework, or else the summary. Until
// one answers it is pending; when neither can, it failed and nothing assumes it.
type WorkflowState = Workflow | "pending" | "failed";

function workflowOf(
  framework: UseQueryResult<Framework>,
  summary: ReturnType<typeof useSdrSummary>,
): WorkflowState {
  if (framework.data)
    return prospectingTemplate(framework.data.definition.template) === "sdr"
      ? "handoff"
      : "qualification";
  if (summary.data) return summary.data.workflow;
  return framework.isLoading || summary.isLoading ? "pending" : "failed";
}

/**
 * My prospecting: the reader's own outcomes this week, their monthly targets
 * on a strip of its own, and what waits on them and on others. One evaluation
 * carries the week and the month, because a target is read over its own
 * calendar month. No figure here takes a pipeline, so none is read.
 */
export function MyProspecting({
  catalog,
  context,
  workflow: framework,
  switcher,
}: Readonly<{
  catalog: Catalog;
  context: AnalyticsContext;
  workflow: UseQueryResult<Framework>;
  switcher: ReactNode;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useCompanyZone();
  const self = prospectingScope(context);
  const filters = useOverviewFilters([], OVERVIEW_DEFAULT_PERIOD.prospecting);
  const readsLeads = useCan("lead", "read");
  const summary = useSdrSummary(self?.id ?? "", !!self?.id && readsLeads);
  const { selection, sdrBlocks } = prospectingQuestion(
    catalog,
    self,
    filters,
    zone,
    workflowTemplate(workflowOf(framework, summary)),
  );
  const { metrics } = selection;
  const validDates = validDateRange(
    filters.period,
    filters.start,
    filters.end,
    todayIn(zone),
  );
  const workflow = workflowOf(framework, summary);
  useOverviewNavigation("prospecting", selection, {
    start: filters.start,
    end: filters.end,
  });
  const query = useReportingEvaluation(
    selection,
    !!self?.id && validDates && metrics.length > 0 && workflow !== "pending",
  );
  const { evidence, evidenceFrom, openEvidence, closeEvidence } =
    useSelectionEvidence(JSON.stringify(selection));
  const weeks = useProspectingWeeks(
    query.data,
    weekOutcome(
      workflowOf(framework, summary),
      catalog.metrics.some((metric) => metric.id === "leads_qualified"),
    ),
  );
  // Each opener keeps the read it was pressed in: a week's column its weeks,
  // every other figure the week's evaluation.
  const openFrom = (reference: ReportingEvidenceRef) =>
    openEvidence(reference, weeksOwn(reference, weeks.data) ?? query.data);
  if (!self?.id) {
    return (
      <SurfaceState
        state="withheld"
        emptyLabel={t("common.empty")}
        loadingLabel={t("analytics.overview.prospecting")}
        detail={{ withheldReason: t("analytics.outcomesOwnLensOnly") }}
      >
        {null}
      </SurfaceState>
    );
  }
  const known = workflow === "handoff" || workflow === "qualification";
  const outcome = weekOutcome(
    workflow,
    catalog.metrics.some((metric) => metric.id === "leads_qualified"),
  );
  const retryWorkflow = () => {
    void framework.refetch();
    void summary.refetch();
  };
  return (
    <>
      <OverviewHead
        switcher={switcher}
        dials={
          <ReportingFilters
            selection={selection}
            showScope={false}
            showPipeline={false}
            showTargets={false}
            showCloseWindow={false}
            dates={{
              from: filters.start,
              through: filters.end,
              onChange: (from, through) => {
                filters.setStart(from);
                filters.setEnd(through);
              },
            }}
            onChange={(next) => {
              if (next.period !== filters.period)
                filters.setPeriod(next.period);
            }}
          />
        }
        caption={validDates ? periodCaption(query.data, locale, t) : undefined}
        view={
          <OverviewViewMenu
            footer={
              <OverviewSaveActions
                selection={
                  query.data
                    ? { ...query.data.selection, blocks: sdrBlocks }
                    : undefined
                }
                scope={scopeKey(self)}
              />
            }
          />
        }
      />
      {problemCodeOf(query.error) === "reporting_interval_invalid" && (
        <ErrorLine error={query.error} />
      )}
      <AnalyticsBoard
        railLabel={t("analytics.board.rail")}
        main={
          <>
            <AnalyticsSheet>
              {validDates ? (
                <QueryGate
                  query={query}
                  pendingLabel={t("analytics.overview.prospecting")}
                >
                  {(evaluation) => (
                    <>
                      <ProspectingReadings
                        evaluation={evaluation}
                        summary={summary}
                        onEvidence={openFrom}
                      />
                      <ProspectingResults
                        evaluation={evaluation}
                        outcome={outcome}
                        workflowState={known ? "known" : workflow}
                        weeks={weeks}
                        onEvidence={openFrom}
                        onRetryWorkflow={retryWorkflow}
                        aside={
                          <MonthlyTargets
                            evaluation={evaluation}
                            ownScope={scopeKey(self)}
                          />
                        }
                      />
                    </>
                  )}
                </QueryGate>
              ) : (
                <EmptyState>{t("reporting.chooseDates")}</EmptyState>
              )}
            </AnalyticsSheet>
            <ProspectingWork
              self={self.id}
              workflow={workflow}
              summary={summary}
              week={query.data}
              weeks={weeks}
              onEvidence={openFrom}
            />
          </>
        }
        rail={
          <>
            {query.data && known && !query.isError && (
              <Suspense fallback={<PendingBody label={t("common.loading")} />}>
                <AssessmentPanel
                  view="prospecting"
                  work={summary.data}
                  workPending={summary.isLoading}
                  selection={query.data.selection}
                  evaluation={query.data}
                  onEvidence={openFrom}
                />
              </Suspense>
            )}
            <DoNext />
          </>
        }
      />
      {evidence && query.data && (
        <ReportingEvidenceDrawer
          key={JSON.stringify(evidence)}
          evaluation={evidenceFrom ?? query.data}
          reference={evidence}
          onClose={closeEvidence}
        />
      )}
    </>
  );
}

// The work around the outcome, each a panel of its own. What waits on others
// comes first, then the handoffs, the meetings ahead and the outcome's history.
function ProspectingWork({
  self,
  workflow,
  summary,
  week,
  weeks,
  onEvidence,
}: Readonly<{
  self: string;
  workflow: WorkflowState;
  summary: ReturnType<typeof useSdrSummary>;
  week: ReportingEvaluation | undefined;
  weeks: ReturnType<typeof useProspectingWeeks>;
  onEvidence: (reference: ReportingEvidenceRef) => void;
}>) {
  const t = useT();
  return (
    <>
      {workflow === "handoff" && <Waiting self={self} summary={summary} />}
      {workflow === "handoff" && week && (
        <Suspense fallback={<PendingBody label={t("common.loading")} />}>
          <HandoffCohort self={self} evaluation={week} />
        </Suspense>
      )}
      <Suspense fallback={<PendingBody label={t("common.loading")} />}>
        <UpcomingMeetings
          self={self}
          summary={summary}
          title={t(
            workflow === "qualification"
              ? "analytics.prospect.prepTitle"
              : "analytics.prospect.upcomingTitle",
          )}
        />
      </Suspense>
      {workflow === "qualification" && <QualificationNote />}
      {week && (
        <AnalyticsSheet>
          <Disclosure summary={t("analytics.prospect.historyTitle")}>
            <Suspense fallback={<PendingBody label={t("common.loading")} />}>
              <OutcomeHistory weeks={weeks} onEvidence={onEvidence} />
            </Suspense>
          </Disclosure>
        </AnalyticsSheet>
      )}
    </>
  );
}

// Handoffs waiting on someone else. Which workflow applies came from the
// framework, so a failed summary says so rather than reading as none waiting.
function Waiting({
  self,
  summary,
}: Readonly<{
  self: string;
  summary: ReturnType<typeof useSdrSummary>;
}>) {
  const t = useT();
  const { locale } = useLocale();
  if (summary.isError) {
    return (
      <Panel title={t("analytics.sdrWaiting")}>
        <PanelBody>
          <SurfaceState
            state="failed"
            emptyLabel={t("common.empty")}
            loadingLabel={t("analytics.sdrWaiting")}
            detail={{ onRetry: () => void summary.refetch() }}
          >
            {null}
          </SurfaceState>
        </PanelBody>
      </Panel>
    );
  }
  const handoffs = summary.data?.handoffs;
  if (!summary.data || !handoffs) return null;
  return (
    <WaitingOnOthers
      self={self}
      locale={locale}
      summary={summary.data}
      totals={handoffs}
    />
  );
}

function QualificationNote() {
  const t = useT();
  return (
    <Disclosure summary={t("reporting.definitions")}>
      <QualificationWorkflow />
    </Disclosure>
  );
}

/** Why prospecting counts qualifications, and who may change that. */
export function QualificationWorkflow() {
  const t = useT();
  const canEdit = useCanWrite("reporting_framework", "update");
  return (
    <p className="t-caption">
      {t("analytics.overview.noHandoffs")}{" "}
      {canEdit ? (
        <AppLink
          className="btn btn-link"
          href={analyticsSectionHref("definitions", new Map())}
        >
          {t("analytics.overview.changeWorkflow")}
        </AppLink>
      ) : (
        t("analytics.overview.workflowWho")
      )}
    </p>
  );
}

function workflowTemplate(workflow: WorkflowState): string | undefined {
  if (workflow === "handoff") return "sdr";
  if (workflow === "qualification") return "sales";
  return undefined;
}

function weekOutcome(
  workflow: WorkflowState,
  events: boolean,
): ProspectingOutcome | undefined {
  if (workflow === "handoff") return "accepted_opportunities";
  if (workflow === "qualification")
    return events ? "leads_qualified" : "leads_promoted";
  return undefined;
}

{
  /* A week's columns answer their own evaluation, so the drawer reads that one. */
}
function weeksOwn(
  reference: ReportingEvidenceRef,
  weeks: ReportingEvaluation | undefined,
): ReportingEvaluation | undefined {
  return reference.group_key?.startsWith("week:") ? weeks : undefined;
}
