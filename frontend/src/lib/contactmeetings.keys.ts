// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { QueryClient } from "@tanstack/react-query";
import { entityTimelineKeys } from "./activitykeys";

export function meetingProposalsKey(contactId: string | undefined) {
  return ["meeting-proposals", contactId];
}

/**
 * Reads the contact's Meetings tab again after a write that changed what it
 * lists: a meeting booked, an invitation sent or one withdrawn. The tab reads
 * the contact's timeline and the open proposals, so both are stale.
 */
export async function refreshContactMeetings(
  client: QueryClient,
  contactId: string,
): Promise<void> {
  await Promise.all(
    [
      meetingProposalsKey(contactId),
      ...entityTimelineKeys("contact", contactId),
    ].map((queryKey) => client.invalidateQueries({ queryKey })),
  );
}
