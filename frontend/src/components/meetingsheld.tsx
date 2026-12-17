// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { QueryKey } from "@tanstack/react-query";
import { type ReactNode, useId } from "react";
import type { components } from "../api/schema";
import { MenuGroup, OverflowMenu } from "../design-system/overflowmenu";
import { PanelGroupHead } from "../design-system/panel";
import { activityDay } from "../format/activitywhen";
import { monthAndYear } from "../format/format";
import { useLocale, useT } from "../i18n";
import { useCanWriteRecord } from "../lib/capability";
import { useViewerZone } from "../lib/viewerzone";
import { worklistKey } from "../lib/workkeys";
import { MeetingFollowUp } from "./meetingaftermath";
import {
  EditHeldMeeting,
  HeldMeetingNotes,
  MeetingOutcome,
} from "./meetingoutcome";
import { type MeetingFace, MeetingRow } from "./meetingrows";
import { MeetingTranscripts } from "./meetingtranscripts";

type Activity = components["schemas"]["Activity"];

/** A month's meetings, newest first, under the month's own name. */
type MonthGroup = Readonly<{ name: string; meetings: Activity[] }>;

function useMonthGroups(held: readonly Activity[]): MonthGroup[] {
  const { locale } = useLocale();
  const zone = useViewerZone();
  const groups: { name: string; meetings: Activity[] }[] = [];
  for (const meeting of held) {
    const name = activityDay(
      meeting.occurred_at,
      meeting.occurred_precision,
      locale,
      zone,
      (at, inLocale, inZone) => monthAndYear(new Date(at), inLocale, inZone),
    );
    const last = groups.at(-1);
    if (last?.name === name) last.meetings.push(meeting);
    else groups.push({ name, meetings: [meeting] });
  }
  return groups;
}

function MonthMeetings({
  group,
  row,
}: Readonly<{ group: MonthGroup; row: (meeting: Activity) => ReactNode }>) {
  const id = useId();
  return (
    <section className="meetingrows-month" aria-labelledby={id}>
      <PanelGroupHead title={group.name} level="h3" id={id} />
      {group.meetings.map(row)}
    </section>
  );
}

/**
 * The meetings behind the reader, newest first, under the name of each month
 * they fall in. The month carries the year, so no row repeats it.
 */
export function HeldMeetingsList({
  held,
  row,
}: Readonly<{
  held: readonly Activity[];
  row: (meeting: Activity) => ReactNode;
}>) {
  const groups = useMonthGroups(held);
  return groups.map((group) => (
    <MonthMeetings key={group.name} group={group} row={row} />
  ));
}

/** The step a row asks for after its outcome was just answered on it. */
export type FollowUp = Readonly<{
  status: "no_show" | "canceled";
  onDone: () => void;
}>;

/** One meeting behind the reader, with one verb in view: the outcome question,
 *  the step just after it, or its notes. The rest wait in its menu. */
export function PastMeetingRow({
  activity,
  faces,
  invalidateKeys,
  onAnswered,
  followUp,
  brief,
}: Readonly<{
  activity: Activity;
  faces: readonly MeetingFace[];
  invalidateKeys: readonly QueryKey[];
  onAnswered: (saved: Activity, status: "no_show" | "canceled") => void;
  followUp?: FollowUp;
  // The brief verb for this row, drawn by the tab that knows its drawer.
  brief: ReactNode;
}>) {
  const t = useT();
  const writable = useCanWriteRecord("activity", activity);
  const asks = Boolean(activity.awaiting_outcome && writable);
  let below: ReactNode = null;
  if (asks)
    below = (
      <MeetingOutcome
        id={activity.id}
        version={activity.version}
        title={activity.subject ?? undefined}
        // The Worklist asks about the same meeting, so an answer here clears it there.
        invalidateKeys={[...invalidateKeys, worklistKey]}
        onAnswered={onAnswered}
      />
    );
  else if (followUp)
    below = (
      <MeetingFollowUp
        activity={activity}
        status={followUp.status}
        invalidateKeys={invalidateKeys}
        onDone={followUp.onDone}
      />
    );
  const readable =
    activity.kind === "meeting" && activity.content_state !== "withheld";
  return (
    <MeetingRow
      activity={activity}
      faces={faces}
      verbTrack
      verb={
        asks ? null : (
          <HeldMeetingNotes
            activity={activity}
            invalidateKeys={invalidateKeys}
            door
          />
        )
      }
      menu={
        readable && (
          <OverflowMenu
            label={t("record.moreActionsFor", {
              subject: activity.subject ?? t("contact.meetings.untitled"),
            })}
            glyphs="action"
          >
            <MenuGroup>
              {brief}
              <MeetingTranscripts
                activity={activity}
                invalidateKeys={invalidateKeys}
                action="files"
              />
            </MenuGroup>
            <MenuGroup>
              <EditHeldMeeting
                activity={activity}
                invalidateKeys={invalidateKeys}
              />
            </MenuGroup>
          </OverflowMenu>
        )
      }
      below={below}
    />
  );
}
