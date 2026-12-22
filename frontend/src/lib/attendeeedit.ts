// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { QueryKey } from "@tanstack/react-query";
import type { components } from "../api/schema";
import type { MeetingAttendees } from "./activitybody";
import { attendeeTimelineKeys } from "./activitykeys";

type Activity = components["schemas"]["Activity"];

/** The two lists an attendee edit sends, each only when it changed. */
export type AttendeePatch = {
  attendee_contact_ids?: string[];
  attendee_user_ids?: string[];
};

/**
 * Whether the attendees of this entry may be changed. A calendar's guest list
 * follows the calendar, so only a meeting or call typed by hand qualifies; the
 * server refuses the rest the same way.
 */
export function attendeesEditable(activity: Activity): boolean {
  return (
    (activity.kind === "meeting" || activity.kind === "call") &&
    activity.source === "manual" &&
    activity.calendar_managed !== true &&
    activity.content_state !== "withheld"
  );
}

/** The colleague who logged the entry, when a member did; they always stay on it. */
export function loggerOf(activity: Activity): string | undefined {
  const stamp = activity.captured_by ?? "";
  return stamp.startsWith("human:") ? stamp.slice("human:".length) : undefined;
}

function sameSet(a: readonly string[], b: readonly string[]): boolean {
  return a.length === b.length && a.every((id) => b.includes(id));
}

/** What to send to move from the attendees the entry was read with to the ones now picked. */
export function attendeePatch(
  seed: MeetingAttendees,
  now: MeetingAttendees,
): AttendeePatch {
  const contacts = now.contacts.map((contact) => contact.id);
  const patch: AttendeePatch = {};
  if (
    !sameSet(
      seed.contacts.map((contact) => contact.id),
      contacts,
    )
  ) {
    patch.attendee_contact_ids = contacts;
  }
  if (!sameSet(seed.colleagueIds, now.colleagueIds)) {
    patch.attendee_user_ids = [...now.colleagueIds];
  }
  return patch;
}

/** The reads an attendee edit makes stale: History of each contact added or removed, and of their companies. */
export function attendeeEditKeys(
  seed: MeetingAttendees,
  now: MeetingAttendees,
): QueryKey[] {
  const before = seed.contacts.map((contact) => contact.id);
  const after = now.contacts.map((contact) => contact.id);
  return attendeeTimelineKeys([
    ...before.filter((id) => !after.includes(id)),
    ...after.filter((id) => !before.includes(id)),
  ]);
}
