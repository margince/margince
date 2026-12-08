// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { userEvent, within } from "storybook/test";
import { StatCard } from "../../design-system/atoms";
import { Panel, PanelBody } from "../../design-system/panel";
import { StoryProviders } from "../../testing/story-utils";
import { useAnalyticsContext } from "./analytics.context";
import { DecisionsPanel } from "./analytics.decisions";
import { BoardChart } from "./analytics.overview.board";
import { ForecastCoverage } from "./analytics.overview.decision";
import { DoNext } from "./analytics.overview.donext";
import { ADMIN_GRANTS, SELF } from "./analytics.overview.fixtures";
import { HeroAside, HeroFacts } from "./analytics.overview.hero";
import { InterventionPanel } from "./analytics.overview.interventions";
import { SalesLead } from "./analytics.overview.lead";
import { SalesLeadFigures } from "./analytics.overview.metrics";
import { MonthlyTargets } from "./analytics.overview.monthly";
import { MyProspecting } from "./analytics.overview.prospecting";
import { prospectingWeeks } from "./analytics.overview.prospectingdata";
import {
  ProspectingReadings,
  ProspectingResults,
} from "./analytics.overview.prospectinghero";
import { OutcomeHistory } from "./analytics.overview.prospectingweeks";
import { SalesReview } from "./analytics.overview.sales";
import { OpenPipelineLine } from "./analytics.overview.salesreadings";
import {
  frames,
  prospectingOn,
  quarterSales,
} from "./analytics.overview.scenariodata";
import {
  isSetup,
  OVERVIEW_SCENARIOS,
  type OverviewView,
  overviewAddress,
} from "./analytics.overview.scenarios.fixtures";
import { installOverviewServer } from "./analytics.overview.server.fixtures";
import { QuarterTrajectory } from "./analytics.overview.trajectory";
import { SalesTray } from "./analytics.overview.tray";
import { EvidenceRecords } from "./reporting.evidencerecords";
import {
  useReportingCatalog,
  useReportingFramework,
} from "./reporting.queries";
import {
  reportingStoryEvaluation,
  reportingStoryRoutes,
} from "./reporting.story-fixtures";
import { WrittenSummary } from "./reporting.written";
import "./analytics.css";

const meta: Meta = {
  title: "Records/Reports/Analytics/Overview parts",
  parameters: { layout: "padded" },
  beforeEach: () => {
    const hash = globalThis.location.hash;
    return () => {
      globalThis.location.hash = hash;
    };
  },
};
export default meta;
type Story = StoryObj;
const sales = quarterSales();
const prospecting = prospectingOn(frames.weekAcrossMonths);

function story(view: OverviewView, children: ReactNode): Story {
  return {
    render: () => {
      const setup = OVERVIEW_SCENARIOS.populated.views[view];
      if (!isSetup(setup)) throw new Error(`No populated ${view} fixture`);
      const evidence = reportingStoryRoutes()["GET /analytics/evidence"];
      if (!evidence)
        throw new Error("The reporting fixture must serve evidence");
      globalThis.location.hash = overviewAddress(view);
      installOverviewServer({
        ...setup,
        routes: {
          ...setup.routes,
          evidence: () =>
            evidence(
              null,
              new URL("https://storybook.local/v1/analytics/evidence"),
            ),
          grants: { ...ADMIN_GRANTS, activity: ["read", "create", "update"] },
        },
      });
      return <StoryProviders>{children}</StoryProviders>;
    },
  };
}

function RoleOverview({ view }: Readonly<{ view: "sales" | "prospecting" }>) {
  const catalog = useReportingCatalog();
  const context = useAnalyticsContext();
  const workflow = useReportingFramework();
  if (!catalog.data || !context.data) return null;
  return view === "sales" ? (
    <SalesReview
      catalog={catalog.data}
      scope={context.data.default_scope}
      switcher={null}
      scopeControl={null}
      emptyNotice={() => null}
    />
  ) : (
    <MyProspecting
      catalog={catalog.data}
      context={context.data}
      workflow={workflow}
      switcher={null}
    />
  );
}

function SalesReadings({
  evaluation = sales,
}: Readonly<{ evaluation?: typeof sales }>) {
  const charts = useQuery({
    queryKey: ["story-sales-charts", evaluation.selection.period],
    queryFn: async () => evaluation,
  });
  return (
    <>
      <SalesLead
        evaluation={evaluation}
        aside={
          <HeroAside
            evaluation={evaluation}
            onApply={() => {}}
            targetSetup={null}
          />
        }
        facts={<HeroFacts evaluation={evaluation} charts={evaluation} />}
        onEvidence={() => {}}
        figures={
          <SalesLeadFigures
            evaluation={evaluation}
            forecastHref="#/analytics/forecast"
            onEvidence={() => {}}
          />
        }
      />
      <SalesTray
        evaluation={evaluation}
        charts={charts}
        forecastHref="#/analytics/forecast"
        onEvidence={() => {}}
        trajectory={
          <QuarterTrajectory
            evaluation={evaluation}
            charts={evaluation}
            onEvidence={() => {}}
          />
        }
      />
    </>
  );
}

// The open pipeline line, and the stage chart the tray shows behind its tab.
function Charts() {
  return (
    <>
      <OpenPipelineLine evaluation={sales} onEvidence={() => {}} />
      <BoardChart
        evaluation={sales}
        kind="stage_distribution"
        onEvidence={() => {}}
      />
    </>
  );
}

function ProspectingFigures() {
  const weeks = useQuery({
    queryKey: ["story-prospecting-weeks"],
    queryFn: async () =>
      prospectingWeeks(
        frames.weekAcrossMonths,
        "leads_qualified",
        [2, 3, 1, 4, 2, 5],
      ),
  });
  return (
    <>
      <ProspectingResults
        evaluation={prospecting}
        outcome="leads_qualified"
        workflowState="known"
        weeks={weeks}
        onEvidence={() => {}}
        onRetryWorkflow={() => {}}
        aside={
          <MonthlyTargets evaluation={prospecting} ownScope={`owner:${SELF}`} />
        }
      />
      <ProspectingReadings
        evaluation={prospecting}
        summary={{ isError: false }}
        onEvidence={() => {}}
      />
      <OutcomeHistory weeks={weeks} onEvidence={() => {}} />
    </>
  );
}

const gaps = {
  ...sales,
  metrics: sales.metrics.map((metric) =>
    metric.id === "forecast_landing"
      ? {
          ...metric,
          forecast_basis: metric.forecast_basis
            ? {
                ...metric.forecast_basis,
                eligible_count: 18,
                priced_count: 16,
                fx_missing_count: 1,
                included_count: 15,
              }
            : undefined,
        }
      : metric,
  ),
};

const managerCall = {
  ...sales,
  metrics: sales.metrics.map((metric): typeof metric =>
    metric.id === "forecast_landing" && metric.forecast_basis
      ? {
          ...metric,
          value: 79_000_000,
          forecast_basis: {
            ...metric.forecast_basis,
            call_minor: 79_000_000,
            call_at: "2026-10-30T09:00:00Z",
            landing: {
              ...metric.forecast_basis.landing,
              measure: "manager_call",
              amount_minor: 79_000_000,
              remaining_minor: 37_000_000,
              system_minor: 76_000_000,
            },
          },
          target_comparison: metric.target_comparison
            ? {
                ...metric.target_comparison,
                basis: "manager_call",
                landing: 79_000_000,
                gap: 1_000_000, // ds:ignore forecast shortfall in minor units
              }
            : undefined,
        }
      : metric,
  ),
};
export const ManagerCallAndDate = story(
  "sales",
  <SalesReadings evaluation={managerCall} />,
);

export const SalesReadingsAndTarget = story("sales", <SalesReadings />);
export const SalesReadingsOnPhone = {
  ...SalesReadingsAndTarget,
  tags: ["uat-phone"],
  globals: { viewport: { value: "phone" } },
};
export const ForecastPopulationGaps = story(
  "sales",
  <StatCard
    label="Pipeline due this quarter"
    value="€1.36m"
    detail={<ForecastCoverage evaluation={gaps} />}
  />,
);
export const PipelineAndCharts = story("sales", <Charts />);
export const ProspectingFiguresAndHistory = story(
  "prospecting",
  <ProspectingFigures />,
);
export const NextWork = story("prospecting", <DoNext />);
export const FirstReviewDecision = story("sales", <DecisionsPanel />);
export const CheckReadFailure = story(
  "sales",
  <InterventionPanel
    interventions={{ state: "failed", list: undefined, unreadSources: 0 }}
    dials={new Map()}
    emptyLabel="No findings"
  />,
);
export const EvidenceRows = story(
  "sales",
  <Panel title="Supporting records">
    <PanelBody>
      <EvidenceRecords
        evaluation={reportingStoryEvaluation}
        reference={{ metric: "bookings_won", context_id: "interval" }}
        zero={false}
        unit="money"
        selectedValue={reportingStoryEvaluation.metrics[0]?.value}
        onClose={() => {}}
      />
    </PanelBody>
  </Panel>,
);
export const DetailReportSummary = story(
  "sales",
  <Panel title="Performance">
    <PanelBody>
      <WrittenSummary evaluation={reportingStoryEvaluation} />
    </PanelBody>
  </Panel>,
);
export const SalesReviewPage = story("sales", <RoleOverview view="sales" />);
export const SalesReviewPageDark = {
  ...SalesReviewPage,
  globals: { theme: "dark" },
};
export const MyProspectingPage = story(
  "prospecting",
  <RoleOverview view="prospecting" />,
);
export const MyProspectingPageOnPhone = {
  ...MyProspectingPage,
  tags: ["uat-phone"],
  globals: { viewport: { value: "phone" } },
};

export const IncompletePipelineReadings: Story = {
  ...story("sales", <SalesReadings evaluation={gaps} />),
  play: async ({ canvasElement }) => {
    // state: the evidence popover is portalled and opens only on a press
    const label = await within(canvasElement).findByText(
      "Pipeline due this quarter",
    );
    const card = label.closest("section");
    if (!card) throw new Error("the pipeline reading drew no card");
    await userEvent.click(
      within(card).getByRole("button", { name: "Evidence" }),
    );
    const body = within(document.body);
    await body.findByText(/2 deals with no amount/);
    await body.findByText(/1 deal with no exchange rate/);
  },
};
