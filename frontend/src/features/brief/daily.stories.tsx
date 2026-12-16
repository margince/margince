// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { HomeDeals } from "../../lib/homedeals";
import {
  dailyDay,
  dailyQuiet,
  dailyUnreviewed,
} from "../../testing/daily.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DailyEdition } from "./daily";

// Home's morning as the Daily edition: the nameplate, today's meetings, the
// newest milestone, the lead and Up next, then deals, leads and other work.
// Every story is one Home read; the deal a milestone names is read once.
const meta: Meta<{ day: HomeDeals }> = {
  title: "Shell/Home/Daily edition",
  parameters: { layout: "padded" },
  args: { day: dailyDay },
  beforeEach: ({ args }) => {
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /home/deals": () => jsonResponse(args.day),
    });
  },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
  render: () => (
    <DailyEdition
      dials={null}
      firstName="Sam"
      doneForYou={null}
      onOpenMeeting={() => {}}
    />
  ),
};
export default meta;

type Story = StoryObj<{ day: HomeDeals }>;

export const FrontPage: Story = {};

export const FrontPageDark: Story = { globals: { theme: "dark" } };

export const FrontPagePhone: Story = {
  globals: { viewport: { value: "phone" } },
};

/** No review ranks the day, so the queue's own first row leads. */
export const WithoutReview: Story = { args: { day: dailyUnreviewed } };

/** A read day with nothing to do: the lead says so and nothing else is drawn. */
export const QuietDay: Story = { args: { day: dailyQuiet } };
