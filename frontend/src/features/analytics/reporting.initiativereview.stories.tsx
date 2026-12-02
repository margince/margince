// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import type { Goal, Members } from "./reporting.initiativegoal";
import { Review } from "./reporting.initiativereview";
import type { SalesInitiative } from "./reporting.initiatives.queries";
import { reportingStoryRoutes } from "./reporting.story-fixtures";

// The initiative drawer's last step: what a launch will enrol and measure.

const meta: Meta = {
  title: "Records/Reports/Analytics/Initiative review",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const AT = "2026-10-01T00:00:00Z";

const initiative: SalesInitiative = {
  id: "11111111-1111-4111-8111-111111111111",
  name: "Quarter opportunities",
  owner_id: "u-maya",
  objective_metric: "bookings_won",
  deadline: "2026-12-31",
  status: "draft",
  include_future: false,
  version: 3,
  created_at: AT,
  updated_at: AT,
};

const goal: Goal = {
  name: initiative.name,
  description: "",
  objective: "bookings_won",
  target: "800000",
  deadline: "2026-12-31",
  includeFuture: false,
  ownerId: "u-maya",
};

const members: Members = {
  data: [
    {
      record_type: "deal",
      record_id: "d-fleet",
      label: "Fleet renewal",
      company_label: "Nordhafen Logistik",
      reason: "picked",
      included: true,
      amount_minor_base: 4_200_000,
    },
    {
      record_type: "deal",
      record_id: "d-harbour",
      label: "Harbour retrofit",
      company_label: "Nordhafen Logistik",
      reason: "rule",
      included: true,
      amount_minor_base: 1_850_000,
    },
  ],
  leads: 0,
  deals: 2,
  companies: 1,
  truncated: false,
};

function reviewWith(contextAnswered: boolean) {
  return () => {
    installFetchStub({
      ...reportingStoryRoutes(),
      ...(contextAnswered
        ? {}
        : { "GET /analytics/context": () => new Promise<Response>(() => {}) }),
    });
    return (
      <StoryProviders>
        <Review initiative={initiative} goal={goal} members={members} />
      </StoryProviders>
    );
  };
}

/** The counts and the known deal value in the company's base currency. */
export const Loaded: Story = { render: reviewWith(true) };

/** Before the base currency is known: the counts, and no amount yet. */
export const CurrencyUnknown: Story = { render: reviewWith(false) };
