/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { PipelineBoard } from "../../design-system/pipelineboard";
import { UTC_ZONE } from "../../format/timezone";
import { LocaleProvider, translate } from "../../i18n";
import { buildStageTotals } from "../../lib/deals.queries";
import type { Deal, Stage } from "./deals";
import { buildColumns } from "./deals.columns";

// A column whose total could not convert every deal says so beside the figure.
// The figure's tooltip names the missing rate and the day rates were read.

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const stage: Stage = {
  id: "qualified",
  pipeline_id: "sales",
  name: "Qualified",
  position: 0,
  semantic: "open",
  win_probability: 50,
};

const deals: Deal[] = [
  {
    id: "priced",
    name: "Fleet retrofit",
    currency: "USD",
    amount_minor: 100_000,
  },
  {
    id: "unpriced",
    name: "Solar pilot",
    currency: "JPY",
    amount_minor: 200_000,
  },
].map<Deal>((row) => ({
  ...row,
  pipeline_id: stage.pipeline_id,
  stage_id: stage.id,
  status: "open",
  source: "manual",
  captured_by: "human:demo",
  created_at: "2026-10-01T00:00:00Z",
  updated_at: "2026-10-01T00:00:00Z",
}));

it.each([
  { now: "2026-12-12T12:00:00Z", date: "1 Oct" },
  { now: "2027-01-01T12:00:00Z", date: "1 Oct 2026" },
])(
  "says which rate is missing and when rates were read at $now",
  async ({ now, date }) => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date(now));
    render(
      <LocaleProvider initial="en">
        <PipelineBoard
          columns={buildColumns(
            [stage],
            deals,
            buildStageTotals(
              [
                {
                  stage_id: stage.id,
                  deals: 2,
                  base_minor: 90_000,
                  weighted_base_minor: 45_000,
                  coverage: {
                    aggregates: ["raw_minor"],
                    partial: true,
                    no_value_deals: 0,
                    no_rate_deals: 1,
                    missing_currencies: ["JPY"],
                  },
                },
              ],
              "EUR",
              "2026-10-01T23:30:00Z",
              UTC_ZONE,
            ),
            { marks: new Map(), unreadable: new Set() },
          )}
          cardHref={(deal) => `#/deals/${deal.id}`}
          zone={UTC_ZONE}
        />
      </LocaleProvider>,
    );

    expect(screen.getByText("Fleet retrofit")).toBeInTheDocument();
    expect(screen.getByText("Solar pilot")).toBeInTheDocument();
    expect(
      screen.getByText("1 deal has no exchange rate (JPY)"),
    ).toBeInTheDocument();
    expect(
      screen.getByText(translate("en", "board.ratesOn", { date })),
    ).toBeInTheDocument();
    const total = screen.getByText("€900");
    act(() => total.focus());
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      /1 deal has no exchange rate \(JPY\).*1 Oct 2026/,
    );
  },
);
