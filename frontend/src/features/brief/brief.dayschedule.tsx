// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ComponentProps, useState } from "react";
import type { Worklist } from "../../lib/worklisttypes";
import { allMeetingsTimed, DayLine } from "./brief.dayline";
import { MeetingBriefDrawer } from "./brief.deferred";
import { calendarDay } from "./brief.facts";
import { MEETING, rowsFrom, SchedulePanel } from "./brief.schedule";

/**
 * Whether the card's foot has a schedule to show. A quiet day leaves it empty;
 * a calendar that stopped syncing says so, or the day would look free. A
 * meeting read that failed is told by the coverage note under it.
 */
function footHolds(day: Worklist): boolean {
  return (
    rowsFrom(day, MEETING).length > 0 || calendarDay(day).state === "unreadable"
  );
}

// The day's meetings; the caller opens one, and a meeting's brief opens here.
export function DaySchedule({
  day,
  state,
  briefOnCard,
  now,
  onOpenMeeting,
}: Readonly<Omit<ComponentProps<typeof SchedulePanel>, "onPrepareMeeting">>) {
  const [prepFor, setPrepFor] = useState<string | null>(null);
  // Mounted from the first open on, so closing the brief plays its exit.
  const [briefAsked, setBriefAsked] = useState(false);
  const prepare = (activityId: string) => {
    setPrepFor(activityId);
    setBriefAsked(true);
  };
  if (!day || !footHolds(day)) return null;
  return (
    <>
      {/* A day with timed meetings lays them on a line; any other day says
          what the calendar holds in the panel's words. */}
      {allMeetingsTimed(day) ? (
        <DayLine
          day={day}
          onOpenMeeting={onOpenMeeting}
          onPrepareMeeting={prepare}
          briefOnCard={briefOnCard}
          now={now}
        />
      ) : (
        <SchedulePanel
          day={day}
          state={state}
          onOpenMeeting={onOpenMeeting}
          onPrepareMeeting={prepare}
          briefOnCard={briefOnCard}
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
