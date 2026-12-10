// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { activityIsAhead } from "../../format/activitywhen";

type Company360 = components["schemas"]["Company360"];

/**
 * The meeting booked ahead, or nothing. A meeting dated at or before `as_of`
 * has happened, so it is history on the timeline, not something ahead. The
 * Meetings tab and the timeline's "ahead" stop both read it here, so the two
 * never name different meetings.
 */
export function upcomingMeeting(
  view: Company360,
  record: string,
): NonNullable<Company360["next_meeting"]> | undefined {
  const meeting = view.next_meeting;
  return meeting &&
    activityIsAhead(
      meeting.starts_at,
      meeting.occurred_precision,
      Date.parse(view.as_of),
      record,
    )
    ? meeting
    : undefined;
}
