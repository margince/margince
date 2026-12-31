// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { factChecks } from "../../lib/factview";
import { readFact } from "../../testing/company.fixtures";
import { StoryProviders } from "../../testing/story-utils";
import { FactPress } from "./companyfactpopover";
import { IDLE_ACTS, SAMPLE_FACTS } from "./companyfacts.fixtures";

const FLAGGED = factChecks(SAMPLE_FACTS, "en")[0];
const PLAIN = readFact({ field: "product", value: "Clamping systems" });

const meta: Meta<typeof FactPress> = {
  title: "Records/Company 360/Fact popover",
  component: FactPress,
  args: { fact: PLAIN, face: "chip", canEdit: true, acts: IDLE_ACTS },
  render: (args) => (
    <StoryProviders>
      <FactPress {...args} />
    </StoryProviders>
  ),
  play: async ({ canvasElement }) => {
    // state: a press opens the receipt, and no prop does.
    await userEvent.click(await within(canvasElement).findByRole("button"));
  },
};
export default meta;
type Story = StoryObj<typeof FactPress>;

export const Open: Story = {};
/** The reason comes first, and Correct leads. */
export const Flagged: Story = {
  args: FLAGGED ? { fact: FLAGGED.fact, check: FLAGGED } : {},
};
export const Confirmed: Story = {
  args: { fact: { ...PLAIN, verified_at: "2026-07-18T08:00:00Z" } },
};
export const ReadOnly: Story = { args: { canEdit: false } };
export const Phone: Story = {
  globals: { viewport: { value: "phone" } },
};
