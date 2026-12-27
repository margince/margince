// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { dealRow } from "../../testing/home.fixtures";
import { StoryProviders } from "../../testing/story-utils";
import { DealHead } from "./home.dealparts";
import "./home.drawer.css";

const DEAL = dealRow("pilot", "act_now", {
  name: "Pilot rollout",
  amount: { amount_minor: 5_080_000, currency: "EUR" },
});

const meta: Meta<typeof DealHead> = {
  title: "Shell/Home/Deal head",
  component: DealHead,
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
  args: { deal: DEAL },
};
export default meta;
type Story = StoryObj<typeof DealHead>;

export const NamedWithItsAmount: Story = {};

/** The reader's role withholds the amount, so the head leaves it out. */
export const AmountWithheld: Story = {
  args: { deal: { ...DEAL, amount_masked: true } },
};

export const NewSinceTheBrief: Story = {
  args: { deal: { ...DEAL, new_since_brief: true } },
};

/** A suggestion is a plain pill, and a passed deadline ends the line in red. */
export const SuggestedAndLate: Story = {
  args: {
    deal: { ...DEAL, state: "suggested" },
    due: { text: "Your follow-up: 21 Dec · 4 days late", late: true },
  },
};
