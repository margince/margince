// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { leadRow } from "../../testing/home.fixtures";
import { StoryProviders } from "../../testing/story-utils";
import { LeadAction } from "./homeleadaction";

// The one main action of a lead row. Reply or Call on a lead the seller owns.
// Take and reply or Take and call on an unassigned lead.
const meta: Meta<typeof LeadAction> = {
  title: "Shell/Home/Lead action",
  component: LeadAction,
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof LeadAction>;

export const Reply: Story = { args: { row: leadRow("a") } };
export const Call: Story = {
  args: { row: leadRow("a", { action: { kind: "call" } }) },
};
export const TakeAndReply: Story = {
  args: { row: leadRow("a", { unassigned: true }) },
};
export const TakeAndCall: Story = {
  args: { row: leadRow("a", { unassigned: true, action: { kind: "call" } }) },
};
