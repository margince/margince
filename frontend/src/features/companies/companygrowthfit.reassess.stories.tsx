// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { ReassessOutcome } from "./companygrowthfit.reassess";

const meta: Meta<typeof ReassessOutcome> = {
  title: "Records/Company 360/Growth fit assessed again",
  component: ReassessOutcome,
  parameters: { layout: "padded" },
  args: {
    bandLabel: "Strong fit",
    outcome: {
      companyId: "o-1",
      changed: true,
      band: "strong",
      present: 6,
      expected: 7,
    },
  },
  render: (args) => (
    <StoryProviders>
      <ReassessOutcome {...args} />
    </StoryProviders>
  ),
};
export default meta;
type Story = StoryObj<typeof ReassessOutcome>;

export const NewResult: Story = {};
export const SameResult: Story = {
  args: {
    outcome: {
      companyId: "o-1",
      changed: false,
      band: "strong",
      present: 6,
      expected: 7,
    },
  },
};
