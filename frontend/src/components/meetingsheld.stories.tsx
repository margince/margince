// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../api/schema";
import { CompanyZoneProvider } from "../lib/companyzone";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { MeetingRow } from "./meetingrows";
import { HeldMeetingsList, PastMeetingRow } from "./meetingsheld";

type Activity = components["schemas"]["Activity"];

// Fourteen hours ahead of UTC, so noon UTC is already the next day here. A
// day entry still reads its own date; an instant reads this zone's.
const RECORD_ZONE = "Pacific/Kiritimati";

const held: Activity = {
  id: "0198f011-dddd-7000-8000-000000000001",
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

const meta: Meta<typeof HeldMeetingsList> = {
  title: "Records/Contact 360/Held meetings",
  component: HeldMeetingsList,
  args: {
    row: (meeting) => (
      <PastMeetingRow
        key={meeting.id}
        activity={meeting}
        faces={[{ name: "Lena Fischer", identity: "u-host" }]}
        invalidateKeys={[]}
        onAnswered={() => undefined}
        brief={null}
      />
    ),
  },
  decorators: [
    (Story) => {
      installFetchStub({
        "GET /me": meRoute({ activity: ["read", "update"] }),
      });
      return (
        <StoryProviders>
          <CompanyZoneProvider zone={RECORD_ZONE}>
            <Story />
          </CompanyZoneProvider>
        </StoryProviders>
      );
    },
  ],
};
export default meta;
type Story = StoryObj<typeof HeldMeetingsList>;

export const Held: Story = { args: { held: [held] } };

// A visit logged by its date alone sits beside one logged at its hour. The
// day entry shows its own date with no clock, though the zone has moved on.
export const DayOnly: Story = {
  args: {
    held: [
      {
        ...held,
        id: "0198f011-dddd-7000-8000-000000000002",
        subject: "Site visit",
        occurred_at: "2026-09-24T12:00:00Z",
        occurred_precision: "day",
      },
      held,
    ],
  },
};

export const DayOnlyPhone: Story = { ...DayOnly, tags: ["uat-phone"] };

// What became of each one, on its tile and in its badge. One held with notes,
// one owing its outcome, a no-show and one called off by them.
const OUTCOMES: Activity[] = [
  {
    ...held,
    writable: true,
    meeting_notes:
      "Agreed the pilot runs at Site 2 first, with the retrofit crew from Hamburg.\n\nNext: pricing.",
  },
  {
    ...held,
    id: "0198f011-dddd-7000-8000-000000000003",
    subject: "Lunch with Alice",
    occurred_at: "2026-09-14T11:00:00Z",
    meeting_status: "booked",
    awaiting_outcome: true,
    writable: true,
  },
  {
    ...held,
    id: "0198f011-dddd-7000-8000-000000000004",
    subject: "Intro call",
    occurred_at: "2026-08-12T08:00:00Z",
    meeting_status: "no_show",
  },
  {
    ...held,
    id: "0198f011-dddd-7000-8000-000000000005",
    subject:
      "Steering committee: retrofit rollout across the three northern plants, with the budget owners and the site leads",
    occurred_at: "2026-08-03T08:00:00Z",
    meeting_status: "canceled",
    meeting_canceled_by: "them",
  },
];

export const Outcomes: Story = { args: { held: OUTCOMES } };

export const OutcomesDark: Story = {
  ...Outcomes,
  globals: { theme: "dark" },
};

export const OutcomesPhone: Story = { ...Outcomes, tags: ["uat-phone"] };

/** A row the reader may discover but not read: no menu, no verb. */
export const Withheld: Story = {
  args: {
    held: [{ ...held, content_state: "withheld", subject: undefined }],
    row: (meeting) => <MeetingRow key={meeting.id} activity={meeting} />,
  },
};
