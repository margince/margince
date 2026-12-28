// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { leadRow } from "../../testing/home.fixtures";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { LeadAction } from "./homeleadaction";

// The one main action of a lead row. Reply or Call on a lead the seller owns.
// An unassigned lead is opened, or handed to a colleague.
const meta: Meta<typeof LeadAction> = {
  title: "Shell/Home/Lead action",
  component: LeadAction,
  decorators: [
    (Story) => {
      installFetchStub({ "GET /me": meRoute({ lead: ["read", "update"] }) });
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
};
export default meta;

type Story = StoryObj<typeof LeadAction>;

export const Reply: Story = { args: { row: leadRow("a") } };
export const Call: Story = {
  args: { row: leadRow("a", { action: { kind: "call" } }) },
};
/** A lead nobody owns: open it first, hand it on second. */
export const Unassigned: Story = {
  args: { row: leadRow("a", { unassigned: true }) },
};
/** The same two on a Home card, where neither is filled. */
export const UnassignedOnACard: Story = {
  args: { row: leadRow("a", { unassigned: true }), quiet: true },
};
