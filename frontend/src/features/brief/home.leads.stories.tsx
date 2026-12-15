// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { homeDeals, leadRow, withLeads } from "../../testing/home.fixtures";
import { StoryProviders } from "../../testing/story-utils";
import { LeadsSection, leadsForSheet } from "./home.leads";
import "./home.css";

// New leads, below Your deals. It shows a late first reply that any SDR may take.
// It also shows a reply with time left, a due attempt and a lead who wrote back.
// The folded line holds the leads that owe nothing today.
const meta: Meta = {
  title: "Shell/Home/Leads",
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj;

const answered = { pending: false, refreshFailed: false, onRetry: () => {} };
const soon = new Date(Date.now() + 42 * 60_000).toISOString();
const late = new Date(Date.now() - 61 * 60_000).toISOString();

const rows = [
  leadRow("a", {
    name: "Jonas Keller",
    company: "Keller Logistik",
    unassigned: true,
    new_since_brief: true,
    score: 86,
    reply: { sla_deadline_at: late, state: "breached" },
  }),
  leadRow("b", {
    name: "Priya Nair",
    score: 62,
    reply: { sla_deadline_at: soon, state: "at_risk" },
    channels: { email: false, call: true },
    action: { kind: "call" },
  }),
  leadRow("c", {
    name: "Tomasz Wrona",
    state: "attempt_due",
    reply: undefined,
    score: 44,
    next_attempt: { at: soon, has_time: true, subject: "Call about the quote" },
    action: { kind: "call" },
  }),
  leadRow("d", {
    name: "Mei Lin",
    state: "answered",
    reply: undefined,
    score: 20,
  }),
];

const day = withLeads(homeDeals(), rows, {
  count: 5,
  next_due_at: new Date(Date.now() + 26 * 3_600_000).toISOString(),
});

export const Current: Story = {
  render: () => (
    <LeadsSection
      data={day}
      rows={leadsForSheet(day, new Set())}
      read={answered}
    />
  ),
};

export const OnlyFolded: Story = {
  render: () => (
    <LeadsSection
      data={withLeads(homeDeals(), [], {
        count: 5,
        next_due_at: new Date(Date.now() + 26 * 3_600_000).toISOString(),
      })}
      rows={[]}
      read={answered}
    />
  ),
};
