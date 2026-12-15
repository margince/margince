// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { LeadPulse, LeadSubtitle } from "./leadheader";

// The head of a lead record: what it does and where, then the two pills that
// say what kind of record this is and where it stands. The pills are the reason
// the file has a story — a terminal lead reads in the closure's own tone, and
// which tone that is has to be read off the screen rather than off the switch.

type Lead = components["schemas"]["Lead"];

const meta: Meta = {
  title: "Records/Leads/Head",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const lead = (over: Partial<Lead> = {}): Lead =>
  ({
    id: "l-1",
    full_name: "Jonas Petersen",
    email: "jonas@nordwind.example",
    company_name: "Nordwind Logistik",
    title: "Head of Fleet",
    status: "contacted",
    score: 72,
    source: "manual",
    captured_by: "human:u1",
    version: 1,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
    ...over,
  }) as Lead;

function head(over: Partial<Lead> = {}) {
  installFetchStub({ "GET /me": meRoute({ lead: ["read"] }) });
  return (
    <StoryProviders>
      <LeadSubtitle lead={lead(over)} />
      <div style={{ display: "flex", gap: "var(--space-2)" }}>
        <LeadPulse lead={lead(over)} />
      </div>
    </StoryProviders>
  );
}

/** A lead being worked: somebody has written to them, and the pill stays quiet. */
export const Contacted: Story = { render: () => head() };

/** Answered: the move is the rep's, so the pill takes the attention look and its dot. */
export const Engaged: Story = { render: () => head({ status: "engaged" }) };

/** A closed lead: promoted reads as done, disqualified as a quiet result. */
export const Promoted: Story = { render: () => head({ status: "promoted" }) };

export const Disqualified: Story = {
  render: () => head({ status: "disqualified" }),
};

/** On the record page the status is a chip that opens the ladder. */
export const WithStageChip: Story = {
  render: () => {
    installFetchStub({ "GET /me": meRoute({ lead: ["read"] }) });
    return (
      <StoryProviders>
        <div style={{ display: "flex", gap: "var(--space-2)" }}>
          <LeadPulse
            lead={lead()}
            stage={<span className="chip chip-dense">Contacted ▾</span>}
          />
        </div>
      </StoryProviders>
    );
  },
};

/** A lead with neither a title nor a company draws no subtitle at all. */
export const NoSubtitle: Story = {
  render: () => head({ title: null, company_name: null }),
};

/** The same pills in dark, where every tone is re-derived. */
export const PromotedDark: Story = {
  globals: { theme: "dark" },
  render: () => head({ status: "promoted" }),
};
