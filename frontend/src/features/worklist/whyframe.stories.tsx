// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { WhyFrame } from "./whyframe";

// The reason a row is listed: the first section of a pane, or a card elsewhere.

const meta: Meta = {
  title: "Patterns/Why frame",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const REASON = "Ana Kessler asked for the Q3 comparison on Monday.";

/** Inside a pane the reason is a plain first section under its heading. */
export const InAPane: Story = {
  render: () => (
    <StoryProviders>
      <WhyFrame plain>
        <p>{REASON}</p>
      </WhyFrame>
    </StoryProviders>
  ),
};

/** Elsewhere the reason is a card. */
export const AsACard: Story = {
  render: () => (
    <StoryProviders>
      <WhyFrame plain={false}>
        <p>{REASON}</p>
      </WhyFrame>
    </StoryProviders>
  ),
};
