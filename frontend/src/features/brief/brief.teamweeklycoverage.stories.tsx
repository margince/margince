// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { teamWeek } from "../../testing/brief.weekfixtures";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import { TeamCoverage, TeamQuality } from "./brief.teamweeklycoverage";

const meta: Meta<typeof TeamCoverage> = {
  title: "Shell/Home/Team week coverage",
  component: TeamCoverage,
  decorators: [
    (Story) => {
      installFetchStub({});
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
};
export default meta;
type Story = StoryObj<typeof TeamCoverage>;

/** A month at risk on its basis, and a quarter with too little history. */
export const Coverage: Story = {
  args: { review: { ...teamWeek, replan_recommended: true } },
};

/** What the team accepted and turned down of Margince's proposals. */
export const Quality: Story = {
  args: { review: teamWeek },
  render: (args) => <TeamQuality {...args} />,
};
