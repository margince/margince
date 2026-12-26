// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { activityPlacedAt } from "../../format/activitywhen";
import { wallClockTime } from "../../format/timezone";
import { useViewerZone } from "../../lib/viewerzone";
import { type CalendarMeeting, overlapping, startOf } from "./daily.week.range";

/** The hours a day's line spans, in minutes from midnight. */
const OPENS = 7 * 60;
const CLOSES = 19 * 60;
const SPAN = CLOSES - OPENS;
/** The least a mark is drawn at, so a short call still shows. */
const LEAST = 15;

const minuteOf = (meeting: CalendarMeeting, zone: string) => {
  const [hours, minutes] = wallClockTime(
    Date.parse(activityPlacedAt(meeting, zone)),
    zone,
  ).split(":");
  return Number(hours) * 60 + Number(minutes);
};

/**
 * One day as a line with a mark for each meeting, from seven to seven. A
 * meeting outside those hours stands at the line's end. The words beside it
 * say the same, so a screen reader skips the line.
 */
export function DayLine({
  meetings,
  nextId,
  now,
}: Readonly<{
  /** Null for a day that was not read; its line is broken rather than empty. */
  meetings: readonly CalendarMeeting[] | null;
  nextId: string | undefined;
  now: number;
}>) {
  const zone = useViewerZone();
  const timed = (meetings ?? []).filter((m) => m.precision !== "day");
  const clash = overlapping(timed);
  return (
    <svg
      className="daily-line"
      viewBox={`0 0 ${SPAN} 10`}
      preserveAspectRatio="none"
      aria-hidden="true"
      data-unread={meetings === null || undefined}
    >
      <line x1="0" x2={SPAN} y1="9.5" y2="9.5" />
      {timed.map((meeting) => {
        const width = Math.max(meeting.minutes ?? LEAST, LEAST);
        const from = minuteOf(meeting, zone) - OPENS;
        const x = Math.min(Math.max(from, 0), SPAN - LEAST);
        const over = clash.has(meeting.id);
        return (
          <rect
            key={meeting.id}
            x={x}
            y={over ? 0.5 : 5}
            width={Math.min(width, SPAN - x)}
            height="4"
            data-next={meeting.id === nextId || undefined}
            data-clash={over || undefined}
            data-past={startOf(meeting) <= now || undefined}
          />
        );
      })}
    </svg>
  );
}
