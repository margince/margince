// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { TEAM_NORD, teamWeek } from "../../testing/brief.weekfixtures";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { TeamWeeklySection } from "./brief.teamweekly";

const meta: Meta<typeof TeamWeeklySection> = {
  title: "Shell/Home/Team week",
  component: TeamWeeklySection,
  args: { teamId: TEAM_NORD },
};
export default meta;
type Story = StoryObj<typeof TeamWeeklySection>;

/** A team's frozen week under the shared head: the week picker, the tiles,
 *  the agenda and the forecast. */
export const Team: Story = {
  decorators: [
    (Story) => {
      installFetchStub({
        "GET /weekly-reviews/team": () => jsonResponse(teamWeek),
      });
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
};
export const TeamPhone: Story = { ...Team, tags: ["uat-phone"] };

/** A team week nobody wrote: one line in place of the report. */
export const NoSnapshot: Story = {
  decorators: [
    (Story) => {
      installFetchStub({
        "GET /weekly-reviews/team": () => new Response(null, { status: 204 }),
      });
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
};
