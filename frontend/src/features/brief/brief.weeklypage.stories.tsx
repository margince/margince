// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { shiftCalendarDay } from "../../format/calendarday";
import { PRIOR_WEEK_START, WEEK_START } from "../../testing/brief.fixtures";
import { busyWeek, emptyWeek } from "../../testing/brief.weekfixtures";
import { READS_RECORDS } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { WeeklyPage } from "./brief.weeklypage";

const meta: Meta<typeof WeeklyPage> = {
  title: "Shell/Home/Weekly page",
  component: WeeklyPage,
};
export default meta;
type Story = StoryObj<typeof WeeklyPage>;

function page(review: unknown, weeks: readonly string[]) {
  return () => {
    installFetchStub({
      "GET /me": meRoute(READS_RECORDS),
      "GET /weekly-reviews": () => jsonResponse({ weeks }),
      "GET /weekly-reviews/latest": () => jsonResponse(review),
      "GET /weekly-plans/current": () =>
        jsonResponse({
          id: "plan",
          local_week_start: shiftCalendarDay(WEEK_START, 7),
          status: "open",
          commitments: [],
        }),
    });
    return (
      <StoryProviders>
        <WeeklyPage />
      </StoryProviders>
    );
  };
}

/** Two weeks to step between, so the rail stands beside the report. */
export const WithRail: Story = {
  render: page(busyWeek, [WEEK_START, PRIOR_WEEK_START]),
};
export const WithRailPhone: Story = { ...WithRail, tags: ["uat-phone"] };

/** One week and no plan constraints: no rail, the report takes the width. */
export const WithoutRail: Story = { render: page(emptyWeek, [WEEK_START]) };
