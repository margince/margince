// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ComponentProps, useState } from "react";
import { lazy } from "../../i18n/lazy";
import { allMeetingsTimed, DayLine } from "./brief.dayline";
import { MeetingBriefDrawer, Quiet } from "./brief.deferred";
import { SchedulePanel } from "./brief.schedule";

const ActivityDetailModal = lazy(
  async () => ({
    default: (await import("../worklist/taskdetailmodal")).ActivityDetailModal,
  }),
  "complete",
  Quiet,
);

// The day's meetings, each opening over Home, as the next one's brief does.
export function DaySchedule({
  day,
  state,
  briefOnCard,
  now,
}: Readonly<
  Omit<
    ComponentProps<typeof SchedulePanel>,
    "onPrepareMeeting" | "onOpenMeeting"
  >
>) {
  const [meeting, setMeeting] = useState<string | null>(null);
  const [prepFor, setPrepFor] = useState<string | null>(null);
  // Mounted from the first open on, so closing the brief plays its exit.
  const [briefAsked, setBriefAsked] = useState(false);
  const prepare = (activityId: string) => {
    setPrepFor(activityId);
    setBriefAsked(true);
  };
  return (
    <>
      {/* A day with timed meetings lays them on a line; any other day says
          what the calendar holds in the panel's words. */}
      {day && allMeetingsTimed(day) ? (
        <DayLine
          day={day}
          onOpenMeeting={setMeeting}
          onPrepareMeeting={prepare}
          briefOnCard={briefOnCard}
          now={now}
        />
      ) : (
        <SchedulePanel
          day={day}
          state={state}
          onOpenMeeting={setMeeting}
          onPrepareMeeting={prepare}
          briefOnCard={briefOnCard}
          now={now}
        />
      )}
      {meeting && (
        <ActivityDetailModal
          activityId={meeting}
          onClose={() => setMeeting(null)}
        />
      )}
      {/* Opening it is what has Margince write the brief. */}
      {briefAsked && (
        <MeetingBriefDrawer
          activityId={prepFor}
          open={prepFor !== null}
          onClose={() => setPrepFor(null)}
        />
      )}
    </>
  );
}
