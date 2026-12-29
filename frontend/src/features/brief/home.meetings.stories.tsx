// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { meetingRow } from "../../testing/brief.fixtures";
import { dailyDay } from "../../testing/daily.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { MeetingsPage } from "./home.meetings";
import "./daily.css";

const inHours = (hours: number) =>
  new Date(Date.now() + hours * 3_600_000).toISOString();

const read = {
  pending: false,
  refreshFailed: false,
  onRetry: () => undefined,
};

const meta: Meta<typeof MeetingsPage> = {
  title: "Shell/Home/Meetings page",
  component: MeetingsPage,
  parameters: { layout: "padded" },
  args: {
    data: {
      ...dailyDay,
      meetings: [
        meetingRow("m1", true, inHours(1)),
        {
          ...meetingRow("m2", false, inHours(3)),
          title: "Pilot scope with Lena",
        },
      ],
      sections: { ...dailyDay.sections, meetings: { state: "loaded" } },
    },
    read,
    onOpenMeeting: () => undefined,
  },
  beforeEach: () => {
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /activities": () =>
        jsonResponse({
          data: [],
          page: { has_more: false },
          calendar: "connected",
        }),
    });
  },
  render: (args) => (
    <StoryProviders>
      <div className="daily" data-surface="daily">
        <MeetingsPage {...args} />
      </div>
    </StoryProviders>
  ),
};
export default meta;
type Story = StoryObj<typeof MeetingsPage>;

/** Today's meetings under the page's head, with how many the day holds. */
export const Filled: Story = {};
export const FilledDark: Story = { globals: { theme: "dark" } };
export const FilledPhone: Story = {
  tags: ["uat-phone"],
  globals: { viewport: { value: "phone" } },
};

/** Nothing today: the head stays, with no count, over the band. */
export const Empty: Story = {
  args: {
    data: {
      ...dailyDay,
      meetings: [],
      sections: {
        ...dailyDay.sections,
        meetings: { state: "loaded", empty_reason: "nothing_due" },
      },
    },
  },
};

export const Loading: Story = {
  args: { data: undefined, read: { ...read, pending: true } },
};

export const Failed: Story = {
  args: { data: undefined, read: { ...read, refreshFailed: true } },
};
