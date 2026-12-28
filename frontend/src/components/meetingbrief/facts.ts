// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What a record page tells the brief drawer about the meeting it opens, taken
// from rows the page already holds. The brief read itself carries neither the
// subject nor the names, and the drawer is opened by an address that holds
// only an id.

import { useState } from "react";
import type { components } from "../../api/schema";
import { namedContactsOf } from "../meetingcontacts";
import type { MeetingFacts } from "./header";

type Activity = components["schemas"]["Activity"];
type NextMeeting = components["schemas"]["Contact360NextMeeting"];

/** Opens the brief for one meeting, naming it when the opener knows its room. */
export type BriefMeeting = (activityId: string, meeting?: MeetingFacts) => void;

/** A timeline row's subject and the contacts it is filed under, by known name. */
export function factsOfActivity(
  activity: Pick<Activity, "subject" | "links">,
  knownContacts: ReadonlyMap<string, string>,
): MeetingFacts {
  const participants = namedContactsOf(activity, knownContacts).map(
    ({ id, name }) => ({ contact_id: id, full_name: name }),
  );
  return { subject: activity.subject, participants };
}

/** The booked next meeting's subject and the contacts the read names in it. */
export function factsOfNext(next: NextMeeting): MeetingFacts {
  return { subject: next.subject, participants: next.participants };
}

/**
 * The facts for the meeting a page's drawer is open on. The address says which
 * meeting is open, and the opener's facts are kept for that id. The booked
 * next meeting answers for itself when it is opened without any.
 */
export function useBriefFacts(
  briefed: string | null,
  next: NextMeeting | undefined,
) {
  const [kept, setKept] = useState<
    Readonly<{ id: string; meeting: MeetingFacts }> | undefined
  >();
  const keep: BriefMeeting = (activityId, meeting) =>
    setKept(meeting ? { id: activityId, meeting } : undefined);
  let meeting: MeetingFacts | undefined;
  if (briefed !== null && kept?.id === briefed) {
    meeting = kept.meeting;
  } else if (briefed !== null && next?.activity_id === briefed) {
    meeting = factsOfNext(next);
  }
  return { meeting, keep };
}
