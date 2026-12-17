// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { homeDeals, leadRow, withLeads } from "../../testing/home.fixtures";
import { buyerReview } from "../../testing/leadreview.fixture";
import { WRITES_RECORDS } from "../../testing/mefixture";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { LeadsSection } from "./home.leads";
import "./home.css";

// The Leads section below Deals. It shows a late first reply that any SDR may take.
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

export const Current: Story = {
  render: () => (
    <LeadsSection
      data={withLeads(homeDeals(), rows, {
        count: 5,
        next_due_at: new Date(Date.now() + 26 * 3_600_000).toISOString(),
      })}
      read={answered}
    />
  ),
};

export const ConfirmedEmpty: Story = {
  render: () => (
    <LeadsSection data={withLeads(homeDeals(), [])} read={answered} />
  ),
};

export const Loading: Story = {
  render: () => (
    <LeadsSection data={undefined} read={{ ...answered, pending: true }} />
  ),
};

export const BuyerEnquiry: Story = {
  render: () => {
    installFetchStub({ "GET /me": meRoute(WRITES_RECORDS) });
    return (
      <LeadsSection
        data={withLeads(homeDeals(), [
          leadRow("l-1", {
            ...buyerReview,
            name: "Jonas Petersen",
            action: { kind: "open_lead" },
            reply: undefined,
            state: "attempt_due",
          }),
        ])}
        read={answered}
      />
    );
  },
};
export const AssessmentAndDormantCount: Story = {
  render: () => {
    installFetchStub({ "GET /me": meRoute({ lead: ["read"] }) });
    const day = withLeads(
      homeDeals(),
      [
        leadRow("a", {
          name: "Priya Nair",
          assessment_status: "review",
          assessment_reason: "Check which proposal the team sent on Monday.",
          state: "attempt_due",
          reply: undefined,
          action: { kind: "open_lead" },
        }),
      ],
      { count: 2 },
    );
    day.leads.dormant_count = 16;
    return <LeadsSection data={day} read={answered} />;
  },
};
export const AssessmentAndDormantCountDark: Story = {
  ...AssessmentAndDormantCount,
  globals: { theme: "dark" },
};
