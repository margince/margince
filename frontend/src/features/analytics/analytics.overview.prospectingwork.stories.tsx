// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import {
  MINE,
  prospectingEvaluation,
  SELF,
  teamReview,
} from "./analytics.overview.fixtures";
import { upcomingMeetings } from "./analytics.overview.prospectingdata";
import {
  HandoffCohort,
  UpcomingMeetings,
} from "./analytics.overview.prospectingwork";
import {
  overviewRoutes,
  upcomingWindow,
} from "./analytics.overview.routes.fixtures";

// A rep's own prospecting work: the meetings booked ahead, and what became of
// the handoffs they submitted in the period.

const AT = "2026-10-31T12:00:00Z";
const summary: components["schemas"]["SdrSummary"] = {
  as_of: AT,
  scope: MINE,
  workflow: "handoff",
  upcoming_meetings: 2,
  upcoming_window: upcomingWindow(AT),
};

const meta = {
  title: "Records/Reports/Analytics/Prospecting work",
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
  beforeEach: () => {
    installFetchStub({
      ...overviewRoutes(),
      "GET /me": meRoute({ report_definition: ["read"] }),
      "GET /analytics/sdr-summary/meetings": () =>
        jsonResponse({
          as_of: AT,
          window: summary.upcoming_window,
          rows: upcomingMeetings(AT),
        }),
      "GET /analytics/sdr-team": () => jsonResponse(teamReview()),
    });
  },
} satisfies Meta;
export default meta;
type Story = StoryObj<typeof meta>;

export const BookedMeetings: Story = {
  render: () => (
    <UpcomingMeetings
      self={SELF}
      summary={{ data: summary, isError: false }}
      title="Booked meetings"
    />
  ),
};

export const HandoffOutcomes: Story = {
  render: () => (
    <HandoffCohort self={SELF} evaluation={prospectingEvaluation()} />
  ),
};
