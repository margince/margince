// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { UTC_ZONE } from "../../format/timezone";
import { StoryProviders } from "../../testing/story-utils";
import { DealHit } from "./searchdealhit";
import "./search.css";

type SearchResult = components["schemas"]["SearchResult"];

const fleet: SearchResult = {
  type: "deal",
  id: "00000000-0000-4000-8000-0000000000d1",
  title: "Fleet retrofit",
  trust_tier: "authoritative",
  standing: {
    state: "open",
    stage: "Proposal",
    amount_minor: 1_200_000,
    currency: "EUR",
    due_on: "2026-12-12",
  },
};

function renderDeal(hit: SearchResult) {
  return (
    <StoryProviders>
      <ul className="search-hits">
        <DealHit
          hit={hit}
          href="#/deals/00000000-0000-4000-8000-0000000000d1"
          marks={[]}
          clock={{
            now: new Date("2026-12-01T09:00:00Z"),
            companyZone: UTC_ZONE,
          }}
        />
      </ul>
    </StoryProviders>
  );
}

const meta = {
  title: "Records/Search deal hit",
  parameters: { layout: "padded" },
} satisfies Meta;
export default meta;
type Story = StoryObj;

// An open deal shows its stage, amount and close date.
export const OpenDeal: Story = { render: () => renderDeal(fleet) };

// A won deal says so in place of its stage, and shows no close date.
export const WonDeal: Story = {
  render: () =>
    renderDeal({ ...fleet, standing: { ...fleet.standing, state: "won" } }),
};
