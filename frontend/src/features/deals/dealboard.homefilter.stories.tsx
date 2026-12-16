// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { type HomeNarrow, HomeNarrowNone } from "./dealboard.homefilter";

// The board's cuts by Home's row of each deal are picked in the Filters
// drawer; what the board itself says is the line for a cut that holds no card.

const meta: Meta = {
  title: "Records/Deals/Pipeline board cuts",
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

// Review deals whose main action is a call: no card on this board is one.
const emptyCut: HomeNarrow = { state: "review", next: "call" };

export const CutHoldsNoCard: Story = {
  render: () => (
    <HomeNarrowNone
      board={{
        narrow: emptyCut,
        narrowed: true,
        shown: [],
      }}
    />
  ),
};
