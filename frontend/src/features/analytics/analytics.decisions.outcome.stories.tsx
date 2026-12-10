// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import type { SalesDecision } from "./analytics.decisions";
import { OutcomeDialog } from "./analytics.decisions.outcome";

// Recording what a review decision's work came to.

const DECISION: SalesDecision = {
  id: "11111111-1111-4111-8111-111111111111",
  decision: "Call the buyer about the budget",
  deal_id: "22222222-2222-4222-8222-222222222222",
  owner_id: "00000000-0000-4000-8000-000000000001",
  review_on: "2026-11-10",
  expected_result: "Budget owner named",
  status: "open",
  done_at: null,
  result: null,
  created_at: "2026-11-03T09:00:00Z",
};

const meta = {
  title: "Records/Reports/Analytics/Record decision outcome",
  component: OutcomeDialog,
  args: { decision: DECISION, onClose: () => {} },
  render: (args) => (
    <StoryProviders>
      <OutcomeDialog {...args} />
    </StoryProviders>
  ),
} satisfies Meta<typeof OutcomeDialog>;
export default meta;
type Story = StoryObj<typeof meta>;

export const Open: Story = {};
