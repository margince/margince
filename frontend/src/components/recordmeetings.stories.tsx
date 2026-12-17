// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Decorator, Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../api/schema";
import { Button } from "../design-system/atoms";
import {
  MEETINGS,
  meeting,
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

type Activity = components["schemas"]["Activity"];

const view = { as_of: "2026-10-01T09:00:00Z", sections_omitted: [] };

const CONTACT = "contact-1";
const linked = {
  links: [{ entity_type: "contact" as const, entity_id: CONTACT }],
};

const withMeetings =
  (data: Activity[] | "failed" | "pending"): Decorator =>
  (Story) => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read", "update"] }),
      "GET /activities": () =>
        data === "pending"
          ? new Promise<Response>(() => undefined)
          : data === "failed"
            ? jsonResponse(
                { title: "Internal error", status: 500, code: "internal" },
                500,
              )
            : jsonResponse({ data, page: { has_more: false } }),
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

const NEXT = {
  activity_id: NEXT_MEETING_ID,
  starts_at: "2026-10-02T09:00:00Z",
  occurred_precision: "instant" as const,
  subject: "Weekly call: rollout planning",
  participants: [{ contact_id: CONTACT, full_name: "Dana Buyer" }],
};

const booking = (lead: boolean) => (
  <>
    <Button variant={lead ? "primary" : undefined}>Book a meeting</Button>
    <Button>Copy my booking link</Button>
  </>
);

const meta: Meta<typeof RecordMeetings> = {
  title: "Records/Record 360/Meetings",
  component: RecordMeetings,
  args: {
    entity: "contact",
    recordId: CONTACT,
    view,
    loading: false,
    onBriefMeeting: () => undefined,
    booking: { verbs: booking },
    knownContacts: new Map([[CONTACT, "Dana Buyer"]]),
  },
};
export default meta;
type Story = StoryObj<typeof RecordMeetings>;

/** Two booked meetings put their count beside "Upcoming". */
export const Booked: Story = {
  decorators: [withMeetings(MEETINGS.map((row) => ({ ...row, ...linked })))],
  args: { next: NEXT },
};

export const BookedDark: Story = { ...Booked, globals: { theme: "dark" } };

export const BookedPhone: Story = { ...Booked, tags: ["uat-phone"] };

// Every state a row can be in, at once. Invitations sending and needing
// attention, notes, an outcome owed, a no-show, one called off, a long title.
const EVERY_STATE: Activity[] = [
  ...MEETINGS.slice(0, 2),
  meeting(
    "0198f011-eeee-7000-8000-000000000001",
    "2026-10-05T09:00:00Z",
    "Pricing follow-up",
    "booked",
    { invitation_status: "pending", host_user_id: "u-host" },
  ),
  meeting(
    "0198f011-eeee-7000-8000-000000000002",
    "2026-10-07T09:00:00Z",
    "Quarterly review with the buying committee, the plant leads and finance, covering the retrofit rollout and the service contract renewal",
    "booked",
    { invitation_status: "needs_attention" },
  ),
  meeting(
    "0198f011-eeee-7000-8000-000000000003",
    "2026-09-29T11:00:00Z",
    "Lunch with Dana",
    "booked",
    { awaiting_outcome: true, writable: true, host_user_id: "u-host" },
  ),
  meeting(
    "0198f011-eeee-7000-8000-000000000004",
    "2026-09-24T08:00:00Z",
    "Site visit, plant 2",
    "held",
    {
      writable: true,
      host_user_id: "u-host",
      meeting_notes:
        "Agreed the pilot runs at Site 2 first. Dana owns the procurement memo.",
    },
  ),
  meeting(
    "0198f011-eeee-7000-8000-000000000005",
    "2026-09-17T07:00:00Z",
    "Steering committee",
    "canceled",
    { meeting_canceled_by: "them" },
  ),
  ...MEETINGS.slice(4),
].map((row) => ({ ...row, ...linked }));

/** The prep note is Margince's own row, and the next meeting's brief the one filled verb. */
export const EveryState: Story = {
  decorators: [withMeetings(EVERY_STATE)],
  args: {
    next: NEXT,
    nextNote: {
      by: "Margince",
      whyNow: "Dana asked for the revised floor plans before this call.",
    },
    nextVerbs: <Button variant="aiQuiet">Draft agenda</Button>,
  },
};

export const EveryStateDark: Story = {
  ...EveryState,
  globals: { theme: "dark" },
};

export const EveryStatePhone: Story = { ...EveryState, tags: ["uat-phone"] };

/** One meeting held, nothing booked: the booking verb leads, filled. */
export const OnePast: Story = {
  decorators: [
    withMeetings(MEETINGS.slice(3, 4).map((row) => ({ ...row, ...linked }))),
  ],
};

export const OnePastPhone: Story = { ...OnePast, tags: ["uat-phone"] };

/** Nothing booked and nothing behind: one empty state with the ways to book. */
export const Empty: Story = { decorators: [withMeetings([])] };

export const EmptyDark: Story = { ...Empty, globals: { theme: "dark" } };

/** A company tab has no booking verb of its own. */
export const EmptyCompany: Story = {
  decorators: [withMeetings([])],
  args: { entity: "company", booking: undefined },
};

/** The record's read is still on its way: rows the shape of meetings. */
export const Loading: Story = {
  decorators: [withMeetings([])],
  args: { view: undefined, loading: true },
};

/** The record's own contact, alone in every meeting, has no faces to show. */
export const NoFaces: Story = {
  decorators: [
    withMeetings(
      MEETINGS.map((row) => ({ ...row, ...linked, host_user_id: undefined })),
    ),
  ],
  args: { next: NEXT },
};

/** A company's rows name its contacts and the host as faces. */
export const CompanyFaces: Story = {
  decorators: [withMeetings(MEETINGS.map((row) => ({ ...row, ...linked })))],
  args: { entity: "company", recordId: "company-1", next: NEXT },
};

/** The record's read is in; the list is still on its way. */
export const ListPending: Story = {
  decorators: [withMeetings("pending")],
  args: { next: NEXT },
};

/** The list failed: the next meeting still leads, with one failure line and one Retry. */
export const ListFailed: Story = {
  decorators: [withMeetings("failed")],
  args: { next: NEXT },
};

/** The reader's role may not see the record's meetings. */
export const Withheld: Story = {
  decorators: [withMeetings([])],
  args: {
    view: { ...view, sections_omitted: ["activities", "next_meeting"] },
  },
};
