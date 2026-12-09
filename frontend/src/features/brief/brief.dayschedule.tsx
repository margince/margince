// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ComponentProps, useState } from "react";
import { allMeetingsTimed, DayLine } from "./brief.dayline";
import { MeetingBriefDrawer } from "./brief.deferred";
import { SchedulePanel } from "./brief.schedule";

// The day's meetings, whose next meeting's brief opens over Home.
export function DaySchedule({
  day,
  state,
  onOpenMeeting,
  now,
}: Readonly<Omit<ComponentProps<typeof SchedulePanel>, "onPrepareMeeting">>) {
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
          onOpenMeeting={onOpenMeeting}
          onPrepareMeeting={prepare}
          now={now}
        />
      ) : (
        <SchedulePanel
          day={day}
          state={state}
          onOpenMeeting={onOpenMeeting}
          onPrepareMeeting={prepare}
          now={now}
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
