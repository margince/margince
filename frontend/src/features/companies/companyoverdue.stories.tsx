// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { OverdueWarning } from "./companyoverdue";

// The overdue band the company page draws over every tab but the Overview,
// where the Focus card holds the same words as a step.

const meta = {
  title: "Records/Company 360/Overdue band",
  parameters: { layout: "padded" },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

export const Overdue: Story = {
  render: () => (
    <StoryProviders>
      <OverdueWarning
        reading={{
          amountMinor: 116_936,
          currency: "EUR",
          count: 1,
          oldestDays: 3,
          dunningLevel: 1,
        }}
      />
    </StoryProviders>
  ),
};

// A figure from a stale sync is said in the past and dated.
export const FromAStaleSync: Story = {
  render: () => (
    <StoryProviders>
      <OverdueWarning
        reading={{
          amountMinor: 116_936,
          currency: "EUR",
          count: 2,
          asOf: "2026-08-10T06:00:00Z",
        }}
      />
    </StoryProviders>
  ),
};
