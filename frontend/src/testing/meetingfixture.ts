// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";

type Activity = components["schemas"]["Activity"];

/** A held meeting logged at its hour, the one the meeting rows tests draw. */
export const HELD_MEETING = meeting(
  "0198f011-cccc-7000-8000-000000000001",
  "2026-09-24T08:00:00Z",
  "Depot walkthrough",
  "held",
);

/** A meeting at `occurredAt`, held or booked as `status` says. */
export function meeting(
  id: string,
  occurredAt: string,
  subject: string,
  status: NonNullable<Activity["meeting_status"]>,
  more: Partial<Activity> = {},
): Activity {
  return {
    occurred_precision: "instant",
    offers_email: false,
    id,
    kind: "meeting",
    subject,
    occurred_at: occurredAt,
    duration_seconds: 1800,
    meeting_status: status,
    is_done: false,
    source: "manual",
    captured_by: "human:host",
    content_state: "available",
    created_at: "2026-09-01T09:00:00Z",
    updated_at: "2026-09-01T09:00:00Z",
    ...more,
  };
}
export const NEXT_MEETING_ID = "0198f011-bbbb-7000-8000-000000000001";
/** Two booked meetings, two held with a host, and one the contact missed. */
export const MEETINGS: Activity[] = [
  meeting(
    "0198f011-bbbb-7000-8000-000000000002",
    "2026-10-09T09:00:00Z",
    "Weekly call: rollout planning",
    "booked",
    { invitation_status: "confirmed" },
  ),
  meeting(
    NEXT_MEETING_ID,
    "2026-10-02T09:00:00Z",
    "Weekly call: rollout planning",
    "booked",
    { invitation_status: "confirmed" },
  ),
  meeting(
    "0198f011-bbbb-7000-8000-000000000003",
    "2026-09-24T08:00:00Z",
    "Weekly call: rollout planning",
    "held",
    {
      duration_seconds: 3600,
      invitation_status: "confirmed",
      host_user_id: "u-host",
    },
  ),
  meeting(
    "0198f011-bbbb-7000-8000-000000000004",
    "2026-09-17T07:00:00Z",
    "Discovery call: scheduling tool",
    "held",
    { host_user_id: "u-host" },
  ),
  meeting(
    "0198f011-bbbb-7000-8000-000000000005",
    "2026-09-10T08:00:00Z",
    "Intro call",
    "no_show",
  ),
];

/** The invitation behind the next booked meeting. */
export const NEXT_INVITATION: components["schemas"]["MeetingInvitation"] = {
  id: NEXT_MEETING_ID,
  status: "confirmed",
  start: "2026-10-02T09:00:00Z",
  end: "2026-10-02T09:30:00Z",
  subject: "Weekly call: rollout planning",
  location: "",
  version: 2,
  provider: "gcal",
  video_call: true,
  video_url: "https://meet.google.com/abc-defg-hij",
};
/** What Load more reads after the first page. */
export const OLDER_MEETINGS: Activity[] = [
  meeting(
    "0198f011-bbbb-7000-8000-000000000006",
    "2026-08-27T08:00:00Z",
    "Kick-off",
    "held",
  ),
];
