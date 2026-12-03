// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Decorator, Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../api/schema";
import {
  MEETINGS,
  NEXT_INVITATION,
  NEXT_MEETING_ID,
} from "../testing/meetingfixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { RecordMeetings } from "./recordmeetings";

const view = { as_of: "2026-10-01T09:00:00Z", sections_omitted: [] };

const withMeetings =
  (data: components["schemas"]["Activity"][]): Decorator =>
  (Story) => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read"] }),
      "GET /activities": () =>
        jsonResponse({ data, page: { has_more: false } }),
      "GET /users/names": () =>
        jsonResponse({
          data: [{ id: "u-host", display_name: "Lena Fischer" }],
        }),
      [`GET /scheduling/invitations/${NEXT_MEETING_ID}`]: () =>
        jsonResponse(NEXT_INVITATION),
    });
    return (
      <StoryProviders>
        <Story />
      </StoryProviders>
    );
  };

const meta: Meta<typeof RecordMeetings> = {
  title: "Records/Record 360/Meetings",
  component: RecordMeetings,
  args: {
    entity: "contact",
    recordId: "contact-1",
    view,
    loading: false,
  },
};
export default meta;
type Story = StoryObj<typeof RecordMeetings>;

/** Two booked meetings put their count beside "Upcoming". */
export const Booked: Story = {
  decorators: [withMeetings(MEETINGS)],
  args: {
    next: {
      activity_id: NEXT_MEETING_ID,
      starts_at: "2026-10-02T09:00:00Z",
      occurred_precision: "instant",
      subject: "Weekly call: rollout planning",
      participants: [],
    },
  },
};

export const BookedDark: Story = { ...Booked, globals: { theme: "dark" } };

export const Empty: Story = { decorators: [withMeetings([])] };
