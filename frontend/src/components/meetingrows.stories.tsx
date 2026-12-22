// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../api/schema";
import { Panel } from "../design-system/panel";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { MeetingRow, MeetingRowsPending } from "./meetingrows";

type Activity = components["schemas"]["Activity"];

// One meeting on the contact's Meetings tab: its date tile, title and the
// span it ran. A meeting logged with its date alone has no span to show.
const meeting: Activity = {
  id: "0198f011-cccc-7000-8000-000000000001",
  kind: "meeting",
  subject: "Depot walkthrough",
  occurred_at: "2026-09-24T08:00:00Z",
  occurred_precision: "instant",
  offers_email: false,
  duration_seconds: 1800,
  meeting_status: "held",
  is_done: false,
  source: "manual",
  captured_by: "human:host",
  content_state: "available",
  created_at: "2026-09-01T09:00:00Z",
  updated_at: "2026-09-01T09:00:00Z",
};

const meta: Meta<typeof MeetingRow> = {
  title: "Records/Contact 360/Meeting row",
  component: MeetingRow,
  decorators: [
    (Story) => {
      installFetchStub({ "GET /me": meRoute({ activity: ["read"] }) });
      return (
        <StoryProviders>
          <Panel title="Meetings">
            <Story />
          </Panel>
        </StoryProviders>
      );
    },
  ],
};
export default meta;
type Story = StoryObj<typeof MeetingRow>;

export const WithItsSpan: Story = { args: { activity: meeting } };

export const DateOnly: Story = {
  args: { activity: { ...meeting, occurred_precision: "day" } },
};

export const DateOnlyDark: Story = {
  ...DateOnly,
  globals: { theme: "dark" },
};

const FACES = [
  { name: "Lena Fischer", identity: "u-host" },
  { name: "Dana Buyer", identity: "contact-1" },
  { name: "Ben Ito", identity: "contact-2" },
  { name: "Mara Klein", identity: "contact-3" },
];

/** Who was there, three faces and the rest as a count, names on hover. */
export const WithFaces: Story = {
  args: {
    activity: {
      ...meeting,
      meeting_notes: "Agreed the pilot runs at Site 2 first.\n\nNext: pricing.",
    },
    faces: FACES,
  },
};

/** Called off: the day struck through, and who called it off in the badge. */
export const CanceledByThem: Story = {
  args: {
    activity: {
      ...meeting,
      meeting_status: "canceled",
      meeting_canceled_by: "them",
    },
    faces: FACES.slice(0, 2),
  },
};

/** A contact who did not come: an amber edge on the tile, and the badge. */
export const NoShow: Story = {
  args: { activity: { ...meeting, meeting_status: "no_show" } },
};

export const NoShowDark: Story = { ...NoShow, globals: { theme: "dark" } };

/** Two lines at most; the badge keeps its place on the title's line. */
export const LongTitle: Story = {
  args: {
    activity: {
      ...meeting,
      subject:
        "Quarterly review with the buying committee, the plant leads and finance, covering the retrofit rollout, the service contract renewal and the training plan",
      meeting_status: "no_show",
    },
    faces: FACES,
  },
};

export const LongTitlePhone: Story = { ...LongTitle, tags: ["uat-phone"] };

/** Invitations still on their way, in one short word each. */
export const InvitationStates: Story = {
  render: () => (
    <>
      {(
        ["pending", "needs_attention", "rescheduling", "canceling"] as const
      ).map((status) => (
        <MeetingRow
          key={status}
          activity={{
            ...meeting,
            id: status,
            meeting_status: "booked",
            invitation_status: status,
          }}
          asOf="2026-09-20T08:00:00Z"
        />
      ))}
    </>
  ),
};

/** While the rows load: a tile and two lines each. */
export const Pending: StoryObj<typeof MeetingRowsPending> = {
  render: () => <MeetingRowsPending label="Upcoming" />,
};
