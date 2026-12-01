// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { formatDate } from "../../format/format.dates";
import { UTC_ZONE } from "../../format/timezone";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { ReportingEvidenceDrawer } from "./reporting.evidence";
import {
  reportingStoryEvaluation,
  reportingStoryRoutes,
} from "./reporting.story-fixtures";

afterEach(cleanup);

type Metric = (typeof reportingStoryEvaluation.metrics)[number];
type Coverage = Metric["coverage"];

const record = {
  key: "meeting",
  source_type: "activity",
  source_id: "00000000-0000-4000-8000-000000000031",
  label: "Trade fair",
  value: 1,
  occurred_at: "2026-09-06T12:00:00Z",
  restricted: false,
};

function openFigure(
  metricId: Metric["id"],
  rows: readonly object[],
  override?: { coverage: Coverage; value: number | null },
) {
  installFetchStub({
    ...reportingStoryRoutes(),
    "GET /analytics/evidence": () =>
      jsonResponse({
        context: reportingStoryEvaluation.context,
        metric: metricId,
        rows,
        truncated: false,
      }),
  });
  render(
    <StoryProviders>
      <ReportingEvidenceDrawer
        evaluation={{
          ...reportingStoryEvaluation,
          metrics: reportingStoryEvaluation.metrics.map((metric) =>
            metric.id === metricId && override
              ? { ...metric, ...override }
              : metric,
          ),
        }}
        reference={{ metric: metricId, context_id: "interval" }}
        onClose={() => {}}
      />
    </StoryProviders>,
  );
}

it("names a record logged by its day with the date alone", async () => {
  openFigure("meetings_held", [{ ...record, occurred_precision: "day" }]);
  const cell = await screen.findByText(
    formatDate(record.occurred_at, "en", UTC_ZONE),
  );
  expect(cell.textContent).not.toMatch(/\d:\d/);
});

it("says a failed figure is unavailable and offers to read it again", async () => {
  openFigure("bookings_won", [], {
    coverage: { status: "failed", withheld: false },
    value: null,
  });
  expect(
    await screen.findByText(en["reporting.evidenceUnavailable"]),
  ).toBeInTheDocument();
  expect(
    screen.getByRole("button", { name: en["common.retry"] }),
  ).toBeInTheDocument();
});

it("lists no records for a figure hidden from the reader", async () => {
  openFigure("bookings_won", [{ ...record, occurred_precision: "instant" }], {
    coverage: { status: "ok", withheld: true },
    value: null,
  });
  expect(
    await screen.findByText(en["reporting.evidenceWithheld"]),
  ).toBeInTheDocument();
  expect(screen.queryByRole("table")).toBeNull();
});

it("explains a measured zero", async () => {
  openFigure("bookings_won", [], {
    coverage: { status: "no_data", withheld: false },
    value: 0,
  });
  expect(
    await screen.findByText(en["reporting.evidenceZero"]),
  ).toBeInTheDocument();
});
