// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { DealPulsePills } from "./deals.pulsepills";

const meta: Meta<typeof DealPulsePills> = {
  title: "Records/Deals/Pulse pills",
  component: DealPulsePills,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <span style={{ display: "flex", gap: "var(--space-2)" }}>
          <Story />
        </span>
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof DealPulsePills>;

/** The team owes the buyer a reply on an open deal. */
export const YourMove: Story = {
  args: { status: "open", archived: false, yourMove: true },
};

/** A lost, archived deal: both pills read grey, since neither asks for a move. */
export const LostAndArchived: Story = {
  args: { status: "lost", archived: true, yourMove: false },
};

export const YourMoveDark: Story = {
  ...YourMove,
  globals: { theme: "dark" },
};
