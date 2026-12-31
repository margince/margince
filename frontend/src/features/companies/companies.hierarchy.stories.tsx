// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { GroupTotalsPanel } from "./companies.hierarchy";
import { RollupPeriodControl } from "./companies.hierarchy.period";

type Rollup = components["schemas"]["CompanyHierarchyRollup"];

// Group totals in the quarter under way, where the step forward is refused, and
// in an earlier one. The weighted deal value is always today's, so it is the
// same in both.

const underWay: Rollup = {
  root_id: "o-1",
  scope: "tree",
  weighted_pipeline: { amount_minor: 2_400_000, currency: "EUR" },
  pipeline_state_at: "2026-10-30T09:00:00Z",
  closed_won: { amount_minor: 1_800_000, currency: "EUR" },
  closed_won_period: {
    grain: "quarter",
    label: "2026-Q4",
    start_at: "2026-10-01T00:00:00Z",
    end_at: "2027-01-01T00:00:00Z",
    anchor: "closed_at",
    chosen: false,
    previous: "2026-Q3",
    next: null,
  },
  activity_count_30d: 14,
  activity_window: {
    start_at: "2026-09-30T09:00:00Z",
    end_at: "2026-10-30T09:00:00Z",
  },
  aggregated_account_count: 3,
  restricted_excluded: [{ id: "o-9", display_name: "Hidden Subsidiary GmbH" }],
  computed_at: "2026-10-30T09:00:00Z",
  current_periods: {
    period_year: "2026",
    period_quarter: "2026-Q4",
    period_month: "2026-10",
  },
};

const earlier: Rollup = {
  ...underWay,
  closed_won: { amount_minor: 5_200_000, currency: "EUR" },
  closed_won_period: {
    ...underWay.closed_won_period,
    label: "2026-Q3",
    start_at: "2026-07-01T00:00:00Z",
    end_at: "2026-10-01T00:00:00Z",
    chosen: true,
    previous: "2026-Q2",
    next: "2026-Q4",
  },
};

function story(
  answer: () => Response = () => jsonResponse(underWay),
): StoryObj {
  return {
    render: () => {
      installFetchStub({ "GET /companies/o-1/hierarchy-rollup": answer });
      return (
        <StoryProviders>
          <GroupTotalsPanel companyId="o-1" />
        </StoryProviders>
      );
    },
  };
}

const meta: Meta = { title: "Records/Company 360/Group totals" };
export default meta;

export const QuarterUnderWay = story();
export const QuarterUnderWayPhone: StoryObj = {
  ...QuarterUnderWay,
  tags: ["uat-phone"],
};
export const EarlierQuarter = story(() => jsonResponse(earlier));

/** The won figure leaves deals out, and says which. */
export const PartialWon = story(() =>
  jsonResponse({
    ...underWay,
    closed_won_coverage: {
      aggregates: ["closed_won"],
      partial: true,
      no_value_deals: 1,
      no_rate_deals: 2,
      missing_currencies: ["JPY"],
    },
  }),
);

export const NoExchangeRate = story(() =>
  jsonResponse(
    { title: "No exchange rate", status: 422, code: "fx_rate_unavailable" },
    422,
  ),
);

export const Failed = story(() =>
  jsonResponse({ title: "Unavailable", status: 503, code: "unavailable" }, 503),
);

/** The control alone, at an earlier quarter: both steps are open. */
export const PeriodSteps: StoryObj = {
  render: () => (
    <StoryProviders>
      <div
        style={{
          display: "flex",
          gap: "var(--space-2)",
          maxInlineSize: "20rem",
        }}
      >
        <RollupPeriodControl
          rollup={earlier}
          period={{ field: "period_quarter", label: "2026-Q3" }}
          loading={false}
          onChange={() => {}}
        />
      </div>
    </StoryProviders>
  ),
};
