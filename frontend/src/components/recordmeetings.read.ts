// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { QueryKey } from "@tanstack/react-query";
import { useState } from "react";
import type { components } from "../api/schema";
import type { useRecordTimeline } from "../design-system/recordtimeline";
import {
  omitted,
  type SectionState,
  type Withholding,
} from "../design-system/surfacestate";
import { undoAction, useToast } from "../design-system/toast";
import { formatNumber } from "../format/format";
import { useLocale, usePlural, useT } from "../i18n";
import { useMemberAvatars, useMemberNames } from "../lib/membernames";
import { useMe } from "../lib/session";
import { useUndoMeetingOutcome } from "./meetingaftermath";
import { namedContactsOf } from "./meetingcontacts";
import type { MeetingRhythmLabels } from "./meetingrhythm";
import { calledOff, type MeetingFace } from "./meetingrows";
import type { FollowUp } from "./meetingsheld";

type Activity = components["schemas"]["Activity"];
type Listed = ReturnType<typeof useRecordTimeline>;
type Answer = "no_show" | "canceled";

/** The composite read a Meetings tab stands on: its clock and what it withheld. */
export type MeetingsView = Withholding & Readonly<{ as_of: string }>;

// Which of the record's meetings lie ahead and which are behind. The clock is
// the read's own `as_of`, so a wrong computer clock files no meeting wrongly.
// The soonest booked one is drawn on its own and is not listed again.
export function splitMeetings(
  listed: readonly Activity[],
  asOf: string,
  nextId: string | undefined,
): Readonly<{
  ahead: Activity[];
  held: Activity[];
}> {
  const now = Date.parse(asOf);
  const at = (activity: Activity) => Date.parse(activity.occurred_at);
  const isAhead = (activity: Activity) =>
    at(activity) > now && !calledOff(activity);
  const others = listed.filter((activity) => activity.id !== nextId);
  // Newest first: the row on top answers "what just happened".
  const held = others
    .filter((activity) => !isAhead(activity))
    .sort((a, b) => at(b) - at(a));
  return { ahead: others.filter(isAhead).sort((a, b) => at(a) - at(b)), held };
}

// The oldest instant the list is read back to. The list arrives newest first,
// so a page not read yet holds only meetings at or before it. Once every page
// is read nothing is out of reach.
export function listedBackTo(
  listed: readonly Activity[],
  hasNextPage: boolean,
): number {
  if (!hasNextPage) return -Infinity;
  return Math.min(...listed.map((row) => Date.parse(row.occurred_at)));
}

// Nothing to draw from: a failed older page or background refresh leaves the
// rows already read standing.
export function readFailed(
  listed: Readonly<{ isError: boolean; activities: readonly unknown[] }>,
): boolean {
  return listed.isError && listed.activities.length === 0;
}

// The past list pages through the record's own meetings read. The composite
// read carries only a first page of every kind.
export function pastState(
  view: Withholding | undefined,
  loading: boolean,
  listed: Listed,
  count: number,
): SectionState {
  if (!view) return loading ? "loading" : "unavailable";
  if (omitted(view, "activities")) return "withheld";
  if (count > 0) return "ready";
  if (readFailed(listed)) return "failed";
  // A first page of meetings still ahead says nothing yet about those past:
  // the panel offers the next page rather than calling itself empty.
  if (listed.hasNextPage) return "ready";
  return listed.isPending ? "loading" : "empty";
}

export function canStartMeetingList(
  recordId: string | undefined,
  view: Withholding | undefined,
  startWhileLoading: boolean,
): boolean {
  if (!recordId) return false;
  return view ? !omitted(view, "activities") : startWhileLoading;
}

// A cached page outlives a withheld section, so the gate is checked too.
export function timelineRead(
  view: Withholding | undefined,
  listed: Readonly<{ isSuccess: boolean; hasNextPage: boolean }>,
) {
  const withheld = view !== undefined && omitted(view, "activities");
  return {
    withheld,
    isSuccess: !withheld && listed.isSuccess,
    hasNextPage: listed.hasNextPage,
  };
}

// A count only once it is the whole count. Until the list reaches the past
// (`pastReached`), meetings still ahead can sit on a page not read yet.
export function bookedCount(
  upcoming: string,
  listed: Readonly<{ isSuccess: boolean; hasNextPage: boolean }>,
  pastReached: boolean,
  booked: readonly unknown[],
): number | null {
  const complete = listed.isSuccess && (pastReached || !listed.hasNextPage);
  if ((upcoming !== "ready" && upcoming !== "empty") || !complete) return null;
  return booked.filter(Boolean).length;
}

// The faces a row shows: who hosted it, then the contacts it is filed under
// whose names the tab already knows. On a contact's own page a face must say
// who else was there, so the contact and the signed-in host are left out.
// A contact the page cannot name is left out too: AvatarStack counts only
// faces it can draw.
export function useFaces(
  listed: readonly Activity[],
  knownContacts: ReadonlyMap<string, string>,
  ownContactId?: string,
) {
  const me = useMe(ownContactId !== undefined).data?.user?.id;
  const hostIds = listed.map((meeting) => meeting.host_user_id ?? "");
  const hosts = useMemberNames(hostIds);
  const photos = useMemberAvatars(hostIds);
  return (meeting: Activity): MeetingFace[] => {
    const host = meeting.host_user_id;
    const hostName = host ? hosts.get(host) : undefined;
    const contacts = namedContactsOf(meeting, knownContacts)
      .filter(({ id }) => id !== ownContactId)
      .map(({ id, name }) => ({ name, identity: id }));
    const hostIsReader = ownContactId !== undefined && host === me;
    return [
      ...(host && hostName && !hostIsReader
        ? [{ name: hostName, identity: host, photo: photos.get(host) }]
        : []),
      ...contacts,
    ];
  };
}

// Answers just given, by meeting, so each row asks what comes next. An Undo
// puts the meeting back to asking how it went.
export function useAnswers(invalidateKeys: readonly QueryKey[]) {
  const t = useT();
  const toast = useToast();
  const undo = useUndoMeetingOutcome(invalidateKeys);
  const [answered, setAnswered] = useState<ReadonlyMap<string, Answer>>(
    new Map(),
  );
  const settle = (id: string) =>
    setAnswered((now) => {
      const rest = new Map(now);
      rest.delete(id);
      return rest;
    });
  const onAnswered =
    (before: Activity) => (saved: Activity, status: Answer) => {
      setAnswered((now) => new Map(now).set(saved.id, status));
      const back = before.meeting_status === "booked" ? "booked" : null;
      toast.show(t("worklist.verb.meetingOutcomeRecorded"), {
        // A calendar invitation holds the status of a meeting it manages. The
        // saved row cannot say so: a past meeting's cancel releases the
        // invitation, so the row before the answer is asked too.
        action:
          before.calendar_managed || saved.calendar_managed
            ? undefined
            : undoAction(t("common.undo"), () => {
                settle(saved.id);
                undo.mutate({ id: saved.id, status: back });
              }),
      });
    };
  const followUpOf = (meeting: Activity): FollowUp | undefined => {
    const status = answered.get(meeting.id);
    if (status === undefined || meeting.meeting_status !== status)
      return undefined;
    if (status === "canceled" && meeting.meeting_canceled_by) return undefined;
    return { status, onDone: () => settle(meeting.id) };
  };
  return { onAnswered, followUpOf };
}

// The rhythm pane's words, in the reader's language. `name` is the record's
// own, for a screen reader's name of the axis.
export function useRhythmLabels(name: string | undefined): MeetingRhythmLabels {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const count =
    (base: Parameters<typeof plural>[0]) =>
    (n: number, more = false) =>
      plural(base, n, {
        count: `${formatNumber(n, locale)}${more ? "+" : ""}`,
      });
  const title = t("contact.meetings.rhythm.title");
  return {
    title,
    label: name ? t("contact.meetings.rhythm.label", { name }) : title,
    meetings: t("contact.meetings.rhythm.meetings"),
    meeting: t("contact.meetings.rhythm.meeting"),
    noShow: t("contact.meetings.noShow"),
    canceled: t("contact.meetings.canceled"),
    awaiting: t("contact.meetings.outcomeMissing"),
    held: count("contact.meetings.rhythm.held"),
    noShows: count("contact.meetings.rhythm.noShows"),
    booked: t("contact.meetings.rhythm.booked"),
    silence: count("contact.meetings.rhythm.silence"),
  };
}
