// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { strong } from "./companygrowthfit.fixtures";
import { GrowthFitReasons, GrowthFitScores } from "./companygrowthfitreasons";

const meta: Meta<typeof GrowthFitReasons> = {
  title: "Records/Company 360/Growth fit reasons",
  component: GrowthFitReasons,
  parameters: { layout: "padded" },
  args: { fit: strong, onOpenReceipt: () => undefined },
  render: (args) => (
    <StoryProviders>
      <div style={{ containerType: "inline-size" }}>
        <GrowthFitReasons {...args} />
      </div>
    </StoryProviders>
  ),
};
export default meta;
type Story = StoryObj<typeof GrowthFitReasons>;

export const EveryGroup: Story = {};
/** A group with nothing in it is left out, not shown empty. */
export const OneSideOnly: Story = {
  args: {
    fit: {
      ...strong,
      negative_factors: undefined,
      whitespace: undefined,
      objections: undefined,
      recommended_angle: undefined,
    },
  },
};
export const Scores: Story = {
  render: () => (
    <StoryProviders>
      <div style={{ containerType: "inline-size" }}>
        <GrowthFitScores fit={strong} />
      </div>
    </StoryProviders>
  ),
};
export const ScoresPhone: Story = { ...Scores, tags: ["uat-phone"] };
