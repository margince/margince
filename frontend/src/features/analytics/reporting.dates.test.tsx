/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { ReportingOverview } from "./reporting.overview";
import {
  reportingStoryEvaluation,
  reportingStoryRoutes,
  reportingStoryScope,
} from "./reporting.story-fixtures";
import { ResultsSummary } from "./reporting.summary";

const originalFetch = globalThis.fetch;
afterEach(() => {
  cleanup();
  globalThis.fetch = originalFetch;
  vi.restoreAllMocks();
  window.location.hash = "";
});

it("shows the server cutoff when a custom range includes future days", async () => {
  window.location.hash =
    "#/analytics/performance?period=custom&from=2026-01-01&through=2026-10-31&pipeline=all";
  installFetchStub(reportingStoryRoutes(reportingStoryEvaluation));
  render(
    <StoryProviders>
      <ReportingOverview view="sales" scope={reportingStoryScope} />
    </StoryProviders>,
  );
  expect(await screen.findByText(/^Actuals through /)).toHaveTextContent(
    "22/09/2026, 14:00",
  );
  expect(
    screen.queryByRole("button", { name: "Retry" }),
  ).not.toBeInTheDocument();
});

it.each([
  {
    name: "oversized",
    from: "2025-01-01",
    through: "2026-10-31",
    message: "Choose an interval of no more than twelve months.",
  },
  {
    name: "reversed",
    from: "2026-10-31",
    through: "2026-01-01",
    message: "Choose an end date on or after the start date.",
  },
])(
  "says what to correct in $name dates without asking the server",
  async ({ from, through, message }) => {
    window.location.hash = `#/analytics/performance?period=custom&from=${from}&through=${through}`;
    const evaluate = vi.fn(() => jsonResponse(reportingStoryEvaluation));
    installFetchStub({
      ...reportingStoryRoutes(),
      "GET /analytics/evaluate": evaluate,
    });
    render(
      <StoryProviders>
        <ReportingOverview view="sales" scope={reportingStoryScope} />
      </StoryProviders>,
    );
    expect(await screen.findByText(message)).toBeVisible();
    expect(
      screen.queryByRole("button", { name: "Retry" }),
    ).not.toBeInTheDocument();
    expect(evaluate).not.toHaveBeenCalled();
  },
);

it("words the server's refusal of an interval by its reason", async () => {
  window.location.hash =
    "#/analytics/performance?period=custom&from=2026-01-01&through=2026-01-31";
  installFetchStub({
    ...reportingStoryRoutes(),
    "GET /analytics/evaluate": () =>
      jsonResponse(
        {
          status: 400,
          code: "reporting_interval_invalid",
          detail: "choose a start date before the reporting cutoff",
          details: { reason: "starts_after_cutoff" },
        },
        400,
      ),
  });
  render(
    <StoryProviders>
      <ReportingOverview view="sales" scope={reportingStoryScope} />
    </StoryProviders>,
  );
  expect(await screen.findByRole("alert")).toHaveTextContent(
    englishCopy["reporting.interval.afterCutoff"],
  );
  expect(screen.queryByText(/reporting cutoff/)).not.toBeInTheDocument();
});

it("labels an empty sales period without calling unknown values zero", () => {
  const evaluation: typeof reportingStoryEvaluation = {
    ...reportingStoryEvaluation,
    metrics: reportingStoryEvaluation.metrics
      .filter((m) => m.id === "bookings_won")
      .map((m) => ({
        ...m,
        value: 0,
        coverage: { ...m.coverage, status: "no_data", eligible_count: 0 },
      })),
  };
  const { rerender } = render(
    <StoryProviders>
      <ResultsSummary evaluation={evaluation} onEvidence={() => {}} />
    </StoryProviders>,
  );
  // The period itself is the page caption's, so the line ends at the word.
  expect(
    screen.getByText(
      new RegExp(`^${englishCopy["reporting.noSalesWon"]}(?: · |$)`),
    ),
  ).toBeVisible();
  rerender(
    <StoryProviders>
      <ResultsSummary
        evaluation={{
          ...evaluation,
          metrics: evaluation.metrics.map((m) => ({
            ...m,
            value: 0,
            coverage: {
              ...m.coverage,
              status: "partial",
              eligible_count: 2,
              priced_count: 0,
            },
          })),
        }}
        onEvidence={() => {}}
      />
    </StoryProviders>,
  );
  expect(
    screen.queryByText(new RegExp(`^${englishCopy["reporting.noSalesWon"]}`)),
  ).not.toBeInTheDocument();
  expect(
    screen.getByText(englishCopy["reporting.status.partial"]),
  ).toBeVisible();
});

it("preserves the server explanation for a broken installation calendar", async () => {
  installFetchStub({
    ...reportingStoryRoutes(),
    "GET /analytics/evaluate": () =>
      jsonResponse(
        {
          status: 400,
          code: "invalid_argument",
          detail: "reporting timezone is unavailable",
        },
        400,
      ),
  });
  render(
    <StoryProviders>
      <ReportingOverview view="sales" scope={reportingStoryScope} />
    </StoryProviders>,
  );
  expect(
    await screen.findByText("reporting timezone is unavailable"),
  ).toBeVisible();
  expect(screen.queryByText(/twelve months/)).not.toBeInTheDocument();
});

it("says this week has not started yet instead of a backwards range at Monday midnight", async () => {
  window.location.hash =
    "#/analytics/performance?period=this_week&pipeline=all";
  const monday = "2026-09-21T00:00:00+02:00";
  const empty = {
    ...reportingStoryEvaluation,
    context: {
      ...reportingStoryEvaluation.context,
      period_kind: "this_week",
      interval: { start_at: monday, end_at: monday },
      evaluated_at: monday,
    },
  };
  installFetchStub(reportingStoryRoutes(empty));
  render(
    <StoryProviders>
      <ReportingOverview view="sales" scope={reportingStoryScope} />
    </StoryProviders>,
  );
  expect(
    await screen.findByText(/^The period starts .*nothing has happened/),
  ).toHaveTextContent(
    "21/09/2026, 00:00 (Central European Summer Time · UTC+2)",
  );
  expect(screen.getAllByText("This week")[0]).toBeVisible();
  expect(screen.queryByText(/^Actuals through /)).not.toBeInTheDocument();
});
