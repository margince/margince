// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, waitFor, within } from "storybook/test";
import { StatStrip } from "../../design-system/statstrip";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { AnalyticsScreen } from "./analytics";
import type { Stage } from "./analytics.cells";
import { ForecastTile } from "./analytics.pipeline";
import { ReportBoard } from "./analytics.reportboard";
import { SECTION_REPORTS } from "./analytics.reports";
import { forecastEvaluation } from "./reporting.scenarios";
import {
  reportingStoryEvaluation,
  reportingStoryRoutes,
  routeSeatEvaluation,
} from "./reporting.story-fixtures";

// The Reports screen for the fe-uat render gate. All three report segments draw
// into ONE surface — a titled card whose head carries "Explain this number"
// beside its title — so each story below is that same card holding a different
// report, which is exactly the drift these stories exist to catch: the screen
// body had no render coverage while three segments grew three different looks.
//
// Every read is stubbed off the same shapes reports.test.tsx exercises; the
// segment stories click the picker in play() because the screen owns the
// selection, and fe-uat waits for the interaction to settle before capturing.

const pipelines = {
  data: [
    {
      id: "pl",
      name: "Sales",
      is_default: true,
      position: 0,
      stages: [
        {
          id: "pl-s1",
          pipeline_id: "pl",
          name: "Qualify",
          position: 1,
          semantic: "open",
          win_probability: 20,
        },
        {
          id: "pl-s2",
          pipeline_id: "pl",
          name: "Proposal sent",
          position: 2,
          semantic: "open",
          win_probability: 60,
        },
      ],
    },
  ],
  page: { next_cursor: null, has_more: false },
};

function run(
  report: string,
  rows: Record<string, unknown>[],
  totalRows = rows.length,
) {
  return jsonResponse({
    report,
    plan: {},
    columns: [],
    rows,
    total_rows: totalRows,
    // The frame every result carries, so the story shows the caption a reader
    // actually meets under each report.
    as_of: "2026-03-04T09:00:00Z",
    timezone: "Europe/Berlin",
    base_currency: "EUR",
    fiscal_year_start_month: 1,
    derivation_url: `/v1/reports/${report}/derivation?by=stage_id&agg=sum:amount_minor:raw_minor&stage_id=pl-s1`,
  });
}

// The converted report returns one row per stage and no currency column: each
// deal was priced into the base currency before anything was summed. Each row
// carries its own handle, so each stage draws its own explain trigger.
const stageHandle = (stageId: string) =>
  `/v1/reports/pipeline-current/derivation?by=stage_id&agg=sum:amount_base_minor:raw_minor&stage_id=${stageId}`;

const stageRows = [
  {
    stage_id: "pl-s1",
    raw_minor: 24686,
    weighted_minor: 4938,
    deal_count: 2,
    derivation_url: stageHandle("pl-s1"),
  },
  {
    stage_id: "pl-s2",
    raw_minor: 1850000,
    weighted_minor: 1110000,
    deal_count: 5,
    derivation_url: stageHandle("pl-s2"),
  },
];

const forecastRows = [
  {
    win_probability_band: "90_plus",
    raw_minor: 2800000,
    weighted_minor: 2380000,
    deal_count: 4,
    currency: "EUR",
  },
  {
    win_probability_band: "60_89",
    raw_minor: 1250000,
    weighted_minor: 500000,
    deal_count: 3,
    currency: "EUR",
  },
  {
    win_probability_band: "30_59",
    raw_minor: 940000,
    weighted_minor: 188000,
    deal_count: 6,
    currency: "EUR",
  },
  {
    win_probability_band: "1_29",
    raw_minor: 90000,
    weighted_minor: 45000,
    deal_count: 1,
    currency: "EUR",
  },
];

const companyRows = [
  {
    company_id: "BÄR Pharma GmbH",
    raw_minor: 2500000,
    deal_count: 4,
    currency: "EUR",
  },
  {
    company_id: "Brandt Systemtechnik",
    raw_minor: 870000,
    deal_count: 2,
    currency: "EUR",
  },
];

const derivation = {
  report: "pipeline-current",
  definition:
    "Sum of open-deal amounts in the base currency, grouped by stage, in Qualify",
  plan: {},
  columns: ["deal", "amount"],
  rows: [
    { deal: "BÄR Pharma — Packaging QA", amount: "€123.43" },
    { deal: "Brandt — Line QA Retrofit", amount: "€123.43" },
  ],
};

const forecastReadings = {
  period_start: "2026-07-01",
  period_end: "2026-09-30",
  scope_kind: "workspace",
  won_minor: 92_000_00,
  evidence_minor: 148_000_00,
  likely_threshold: 90,
  by_source: {
    stage: { open_minor: 240_000_00, weighted_minor: 132_000_00 },
    human: { open_minor: 0, weighted_minor: 0 },
    margince: { open_minor: 0, weighted_minor: 0 },
  },
  open_minor: 240_000_00,
  weighted_minor: 132_000_00,
  eligible_count: 52,
  priced_count: 52,
  confirmed_date_count: 31,
  fx_missing_count: 0,
  as_of: "2026-09-04T06:00:00Z",
  timezone: "Europe/Berlin",
  base_currency: "EUR",
  current_call: {
    id: "22222222-2222-4222-8222-222222222222",
    amount_minor: 200_000_00,
    currency: "EUR",
    scope_kind: "workspace",
    period_start: "2026-07-01",
    period_end: "2026-09-30",
    author_id: "11111111-1111-4111-8111-111111111111",
    created_at: "2026-07-10T09:00:00Z",
  },
};

const routes: RouteMap = {
  ...reportingStoryRoutes(),
  "GET /analytics/evaluate": () =>
    jsonResponse(
      globalThis.location.hash.includes("/forecast")
        ? forecastEvaluation
        : reportingStoryEvaluation,
    ),
  "GET /me": meRoute({
    forecast: ["create"],
    report_definition: ["read"],
    reporting_framework: ["read"],
  }),
  "GET /analytics/context": () =>
    jsonResponse({
      default_scope: { kind: "workspace", label: "Whole company" },
      allowed_scopes: [{ kind: "workspace", label: "Whole company" }],
      capabilities: {
        view_manager_forecast: true,
        submit_manager_forecast: true,
      },
      as_of: "2026-09-04T00:00:00Z",
      timezone: "Europe/Berlin",
      base_currency: "EUR",
    }),
  "GET /pipelines": () => jsonResponse(pipelines),
  "POST /reports/pipeline-current": () => run("pipeline-current", stageRows),
  "POST /reports/forecast": () => run("forecast", forecastRows),
  "POST /reports/open-deals-per-company": () =>
    run("open-deals-per-company", companyRows),
  "GET /reports/pipeline-current/derivation": () => jsonResponse(derivation),
  // The Forecast section's own reads: the period's readings, no check run yet,
  // and the size of the first check. No run yet answers 204.
  "GET /forecast": () => jsonResponse(forecastReadings),
  "GET /users/names": (_body, url) =>
    jsonResponse({
      data: url.searchParams
        .getAll("id")
        .map((id) => ({ id, display_name: "Alex Quinn" })),
    }),
  "GET /forecast/assurance": () => new Response(null, { status: 204 }),
  "GET /forecast/assurance/preview": () =>
    jsonResponse({
      started: false,
      eligible_deals: forecastReadings.eligible_count,
      findings: [],
      readiness: "ready",
      sources: [],
    }),
};

function screenStory() {
  installFetchStub(routes);
  return (
    <StoryProviders>
      <AnalyticsScreen />
    </StoryProviders>
  );
}

// Press each named button in turn, waiting for it to exist first.
//
// VARIADIC rather than one name, because the screen's two sections are a tab
// apart: the report cards live under Pipeline and the Forecast tab is the
// default, so anything inside a report card takes two presses to reach.
//
// The NAME stays `clickButton` deliberately. Widening it to take several was a
// rename first, and the rename cost a red pipeline: this file gains stories on
// main while a branch is open, a new one arrived calling the old name, and the
// merge compiled a call to a symbol neither side had broken by itself. A
// signature can widen without every existing caller having to move.
const clickButton =
  (...names: readonly string[]) =>
  async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    // state: a section opens on a press of its tab
    for (const name of names) {
      const tab = await within(canvasElement.ownerDocument.body).findByRole(
        "button",
        { name },
      );
      await userEvent.click(tab);
      await waitFor(() => expect(tab).toHaveAttribute("aria-pressed", "true"));
    }
  };

// A phone has room for the first sections only, so the rest are chosen from
// the strip's "More" menu.
const pickFoldedSection =
  (name: string) =>
  async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    // state: a folded section opens from the strip's More menu, which closes on the pick
    const page = within(canvasElement.ownerDocument.body);
    const more = await page.findByRole("button", {
      name: englishCopy["record.tabs.moreLabel"],
    });
    await userEvent.click(more);
    await userEvent.click(await page.findByRole("button", { name }));
    await waitFor(() => expect(more).toHaveAttribute("aria-expanded", "false"));
  };

// Every Pipeline card carries its own explain verb. The stage card's is the one
// whose derivation these stories stub, so the press is scoped to that card.
async function explainStageCard({
  canvasElement,
}: {
  canvasElement: HTMLElement;
}) {
  // state: the derivation card opens only once the card's explain verb is pressed
  await clickButton("Pipeline")({ canvasElement });
  const card = await within(canvasElement.ownerDocument.body).findByRole(
    "region",
    { name: englishCopy["analytics.reportDeals"] },
  );
  await userEvent.click(
    await within(card).findByRole("button", {
      name: englishCopy["explain.open"],
    }),
  );
  await within(canvasElement.ownerDocument.body).findByText(
    englishCopy["explain.title"],
  );
}

const meta: Meta = { title: "Records/Reports/Page" };
export default meta;

type Story = StoryObj;

// The default segment: the stage table inside the report card, the explain verb
// in the card's head, and the open value drawn as a bar with its weighted part.
export const DealsByStage: Story = {
  render: screenStory,
  play: clickButton("Pipeline"),
};

// The section the screen opens on: the answer with the period drawn as won,
// evidence and best case against the call, the readings under it, and the
// checks beside the receipt.
export const Forecast: Story = {
  render: screenStory,
};

// The company table, which is a CARD in the Pipeline section rather than a
// segment of its own — there is no per-report picker, so the tab is the whole
// selection. This story asked for a button by the card's title and found none.
export const OpenDealsPerCompany: Story = {
  render: screenStory,
  play: clickButton("Pipeline"),
};

// The company report past the server's cap: the rows it sent, the count left
// out beneath them, and no count links.
export const OpenDealsPerCompanyCapped: Story = {
  render: () => {
    installFetchStub({
      ...routes,
      "POST /reports/open-deals-per-company": () =>
        run("open-deals-per-company", companyRows, 1250),
    });
    return (
      <StoryProviders>
        <AnalyticsScreen />
      </StoryProviders>
    );
  },
  play: async (context) => {
    // state: the capped rows arrive once the Pipeline section opens
    await clickButton("Pipeline")(context);
    await within(context.canvasElement).findByText("1,248 more not shown");
  },
};

export const OpenDealsPerCompanyCappedDark: Story = {
  ...OpenDealsPerCompanyCapped,
  globals: { theme: "dark" },
};

export const OpenDealsPerCompanyCappedPhone: Story = {
  ...OpenDealsPerCompanyCapped,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  play: async (context) => {
    // state: the capped rows arrive once the folded Pipeline section opens
    await pickFoldedSection("Pipeline")(context);
    await within(context.canvasElement).findByText("1,248 more not shown");
  },
};

// The performance section: closed outcomes beside stage velocity, every
// duration the server's own, and a withheld percentile rendered as words
// rather than a zero.
export const Performance: Story = {
  render: screenStory,
  play: clickButton("Performance"),
};

// The seat's own outcomes: targets, pipeline and meetings under an owner lens.
const ownLensRoutes: RouteMap = {
  ...routes,
  "GET /me": meRoute({
    report_definition: ["read"],
    reporting_framework: ["read"],
    sales_target: ["read"],
  }),
  "GET /analytics/context": () =>
    jsonResponse({
      default_scope: { kind: "owner", id: "u-rep-1", label: "Riley Rep" },
      allowed_scopes: [{ kind: "owner", id: "u-rep-1", label: "Riley Rep" }],
      capabilities: {
        view_manager_forecast: false,
        submit_manager_forecast: false,
      },
      as_of: "2026-09-04T00:00:00Z",
      timezone: "Europe/Berlin",
      base_currency: "EUR",
    }),
  "POST /reports/activities-by-kind": () =>
    run("activities-by-kind", [
      { meeting_status: "booked", meetings: 2 },
      { meeting_status: "held", meetings: 3 },
      { meeting_status: "no_show", meetings: 1 },
    ]),
};

// Source health under the ops grant: one read source with its instant, and
// every unread state in its own words.
const coverageRoutes: RouteMap = {
  ...routes,
  "GET /analytics/coverage": () =>
    jsonResponse({
      run_id: "r1",
      as_of: "2026-09-05T02:00:00Z",
      sources: [
        {
          source: "mail",
          state: "checked",
          checked_through: "2026-09-05T01:30:00Z",
        },
        {
          source: "offers",
          state: "checked",
          checked_through: "2026-09-05T02:00:00Z",
        },
        { source: "calendar", state: "stale" },
        { source: "documents", state: "not_connected" },
      ],
    }),
};

const deliveryRoutes: RouteMap = {
  ...routes,
  "POST /reports/projects-by-phase": () =>
    run("projects-by-phase", [
      {
        phase: "delivering",
        projects: 3,
        open_deal_value_minor: 400000,
        won_deal_value_minor: 900000,
      },
    ]),
  "POST /reports/project-commitments": () =>
    run("project-commitments", [
      {
        project_id: "p1",
        name: "Rollout Nord",
        phase: "delivering",
        open_commitments: 5,
        overdue_commitments: 2,
      },
    ]),
  "POST /reports/projects-gone-quiet": () => run("projects-gone-quiet", []),
};

const PIPELINE_STAGES: readonly Stage[] = [
  {
    id: "pl-s1",
    pipeline_id: "pl",
    name: "Qualify",
    position: 1,
    semantic: "open",
    win_probability: 20,
  },
  {
    id: "pl-s2",
    pipeline_id: "pl",
    name: "Proposal sent",
    position: 2,
    semantic: "open",
    win_probability: 60,
  },
];

// The Pipeline tab's report cards on their own: the tables stacked beside
// the probability bands, and the widest table under both.
export const PipelineBoard: Story = {
  render: () => {
    installFetchStub(routes);
    return (
      <StoryProviders>
        <ReportBoard
          reports={SECTION_REPORTS.pipeline}
          stages={PIPELINE_STAGES}
          locale="en"
        />
      </StoryProviders>
    );
  },
};

export const Delivery: Story = {
  render: () => {
    installFetchStub(deliveryRoutes);
    return (
      <StoryProviders>
        <AnalyticsScreen />
      </StoryProviders>
    );
  },
  play: clickButton("Delivery"),
};

export const DataCoverage: Story = {
  render: () => {
    installFetchStub({
      ...coverageRoutes,
      "GET /me": meRoute({ data_coverage: ["read"] }),
    });
    return (
      <StoryProviders>
        <AnalyticsScreen />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the coverage section opens from the Setup page, which marks no tab
    const page = within(canvasElement.ownerDocument.body);
    await userEvent.click(
      await page.findByRole("button", { name: englishCopy["analytics.setup"] }),
    );
    await userEvent.click(
      await page.findByRole("button", {
        name: englishCopy["analytics.sectionCoverage"],
      }),
    );
    await page.findByText(englishCopy["analytics.coverageSub"]);
  },
};

export const MyOutcomes: Story = {
  render: () => {
    installFetchStub(ownLensRoutes);
    // A quarter target on meetings, a month target on sales, none on the rest.
    routeSeatEvaluation({
      meetings_held: { actual: 10, targets: { fiscal_quarter: 15 } },
      bookings_won: { actual: 21_600_000, targets: { month: 30_000_000 } },
    });
    return (
      <StoryProviders>
        <AnalyticsScreen />
      </StoryProviders>
    );
  },
  play: clickButton("My outcomes"),
};

// The seat's readings with NOTHING behind them. The lens answered and the seat
// holds no open deal, which is a reading — and a different one from a read that
// failed or one still in flight, all three of which used to say "Nothing to
// read yet".
export const MyOutcomesEmpty: Story = {
  render: () => {
    installFetchStub({
      ...ownLensRoutes,
      "POST /reports/pipeline-current": () => run("pipeline-current", []),
    });
    routeSeatEvaluation({});
    return (
      <StoryProviders>
        <AnalyticsScreen />
      </StoryProviders>
    );
  },
  play: clickButton("My outcomes"),
};

// "Explain this number" open: the report card above, the derivation card below
// it, both the same titled-card surface.
export const Explain: Story = {
  render: screenStory,
  // Pipeline first: the explain verb belongs to a report card's head, and
  // the Forecast section the screen opens on draws no report cards at all.
  play: explainStageCard,
};

// One stage's figure explained in a drawer, over the table it came from.
export const ExplainRow: Story = {
  render: screenStory,
  play: async (context) => {
    // state: the explain drawer is portalled and exists only once pressed
    await clickButton("Pipeline")(context);
    await userEvent.click(
      await screen.findByRole("button", { name: "Explain Qualify" }),
    );
    await screen.findByRole("dialog");
  },
};

// The derivation card while its read is still in flight: the definition line,
// then two skeleton lines where the breakdown will land.
export const ExplainLoading: Story = {
  render: () => {
    installFetchStub({
      ...routes,
      "GET /reports/pipeline-current/derivation": () =>
        new Promise<Response>(() => {}),
    });
    return (
      <StoryProviders>
        <AnalyticsScreen />
      </StoryProviders>
    );
  },
  play: explainStageCard,
};

// The door, and the tile that has none. Five tiles partition the pipeline into
// probability bands, and "which deals are in this band" is the first question
// anyone asks of one. A band the server added after this build has no range to
// open, so it draws no door. A reader sees the difference between a figure that
// opens and one that is an end.
export const ForecastDoors: Story = {
  render: () => (
    <StoryProviders>
      <StatStrip>
        <ForecastTile
          label="90% or more"
          amountMinor={1_240_000}
          weightedMinor={1_116_000}
          dealCount={8}
          currency="EUR"
          locale="en"
          dealsUrl="#/deals?win_probability=90..100"
        />
        <ForecastTile
          label="95_plus"
          amountMinor={320_000}
          weightedMinor={96_000}
          dealCount={3}
          currency="EUR"
          locale="en"
        />
      </StatStrip>
    </StoryProviders>
  ),
};

// The four absences a slot has to tell apart, side by side. They are four
// different facts, and none of them but a stored zero may be drawn as €0.00. A band
// the report returned no row for was measured in no currency at all. A band of
// deals nobody priced has a currency but no figure. A band whose deals are
// counted answers with the count and says the amount is what is missing. A
// stored zero is a figure.
export const ForecastAbsences: Story = {
  render: () => (
    <StoryProviders>
      <StatStrip>
        <ForecastTile
          label="No deals"
          amountMinor={null}
          weightedMinor={null}
          currency="EUR"
          locale="en"
        />
        <ForecastTile
          label="Unpriced"
          amountMinor={null}
          weightedMinor={null}
          currency={null}
          locale="en"
        />
        <ForecastTile
          label="Counted, unpriced"
          amountMinor={null}
          weightedMinor={null}
          dealCount={7}
          currency="EUR"
          locale="en"
        />
        <ForecastTile
          label="Stored zero"
          amountMinor={0}
          weightedMinor={0}
          currency="EUR"
          locale="en"
        />
      </StatStrip>
    </StoryProviders>
  ),
};

// A currency whose scale is not the euro's, so a minor-unit slip shows up as
// three orders of magnitude rather than as a rounding difference.
export const ForecastZeroDecimalCurrency: Story = {
  render: () => (
    <StoryProviders>
      <StatStrip>
        <ForecastTile
          label="Commit"
          amountMinor={4500000000}
          weightedMinor={1800000000}
          currency="VND"
          locale="en"
        />
      </StatStrip>
    </StoryProviders>
  ),
};

// One forecast slot on its own, in the plate it actually renders in: the raw
// total is the reading, the weighted total the basis it was drawn from.
export const ForecastSlots: Story = {
  render: () => (
    <StoryProviders>
      <StatStrip>
        <ForecastTile
          label="Commit"
          amountMinor={2800000}
          weightedMinor={2380000}
          currency="EUR"
          locale="en"
        />
        <ForecastTile
          label="Best case"
          amountMinor={1250000}
          weightedMinor={500000}
          currency="EUR"
          locale="en"
        />
        <ForecastTile
          label="Omitted"
          amountMinor={0}
          currency="EUR"
          locale="en"
        />
        {/* The money covers only part of what the category holds, so the
            second fragment states the GAP instead of the plain count. */}
        <ForecastTile
          label="Pipeline"
          amountMinor={4100000}
          weightedMinor={1600000}
          dealCount={9}
          coverage={{
            partial: true,
            noValue: 1,
            noRate: 2,
            rateCurrencies: ["JPY"],
          }}
          currency="EUR"
          locale="en"
        />
      </StatStrip>
    </StoryProviders>
  ),
};

// At 390px. The strip folds to full-width ROWS — every slot declares
// `narrow="row"` — because two slots abreast on a phone clip the label AND
// ellipsize the figure, and a clipped number is a different number. The
// hairline between rows is the plate's; the tiles lose their boxes.
export const ForecastSlotsPhone: Story = {
  ...ForecastSlots,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// The seat's own two readings at 390px, where the door in each row's foot has
// to stay a thumb target of its own.
export const MyOutcomesPhone: Story = {
  ...MyOutcomes,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  play: pickFoldedSection("My outcomes"),
};
