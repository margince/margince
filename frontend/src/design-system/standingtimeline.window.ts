// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { activityHasBegun } from "../format/activitywhen";
import type {
  TimelineEvent,
  TimelineGap,
  TimelineMark,
} from "./standingtimeline";
import { axisOf, instant } from "./standingtimeline.layout";
import type { markerSpots } from "./standingtimeline.marks";
import { quietGap } from "./standingtimeline.stops";
import { type TimelineZoom, zoomStart } from "./standingtimeline.zoom";

// The silence a record draws when its caller names none: a decided record
// waits on nobody, so it has none of its own.
export function ownSilence(
  events: readonly TimelineEvent[],
  marks: readonly TimelineMark[],
  today: number,
  words: Parameters<typeof quietGap>[2],
): TimelineGap | undefined {
  if (events.some((event) => event.outcome !== undefined)) {
    return undefined;
  }
  return quietGap(marks, today, words);
}

// Whether a zoom shows nothing at all. A silence that began before it already
// says so in its own words.
export function saysNothing(
  shown: readonly TimelineEvent[],
  lane: readonly TimelineMark[],
  silence: TimelineGap | undefined,
  start: number,
): boolean {
  if (shown.length > 0 || lane.length > 0) {
    return false;
  }
  return !(silence && instant(silence.from) < start);
}

// The dated events that draw a marker: those whose activities have no chip.
export function unchipped(
  shown: readonly TimelineEvent[],
  lane: readonly TimelineMark[],
): TimelineEvent[] {
  const onLane = new Set(lane.map((mark) => mark.key));
  return shown.filter(
    (event) =>
      !event.activityIds?.length ||
      !event.activityIds.every((id) => onLane.has(id)),
  );
}

// The longest-owed slipped date on the line, from which to today is overdue.
// Its line stands where the marker holding its event does.
export function overdueLine(
  shown: readonly TimelineEvent[],
  markers: readonly TimelineEvent[],
  spots: ReturnType<typeof markerSpots>,
  {
    today,
    canvasPx,
    pctOf,
  }: Readonly<{
    today: number;
    canvasPx: number;
    pctOf: (at: string) => number;
  }>,
) {
  const overdue = shown.find(
    (event) => event.kind === "late" && instant(event.at) <= today,
  );
  if (!overdue) {
    return undefined;
  }
  const spot = spots.find(({ members }) =>
    members.some((index) => markers[index] === overdue),
  );
  return {
    key: overdue.key,
    pct: spot && canvasPx > 0 ? (spot.px / canvasPx) * 100 : pctOf(overdue.at),
  };
}

export type LineWindow = ReturnType<typeof lineWindow>;

// What one zoom shows: its start, the events and marks inside it, and its axis.
export function lineWindow(
  zoom: TimelineZoom,
  {
    events,
    marks,
    begun,
    today,
    record,
    whole,
  }: Readonly<{
    events: readonly TimelineEvent[];
    marks: readonly TimelineMark[];
    begun: readonly number[];
    today: number;
    record: string;
    whole: boolean;
  }>,
) {
  const from = zoomStart(zoom, today, [
    ...events.map((event) => instant(event.at)),
    ...begun,
  ]);
  const shown = events
    .filter((event) => instant(event.at) >= from)
    .sort((a, b) => instant(a.at) - instant(b.at));
  const lane = marks
    .filter(
      (mark) =>
        instant(mark.at) >= from &&
        activityHasBegun(mark.at, mark.precision, today, record),
    )
    .sort((a, b) => instant(a.at) - instant(b.at));
  const axis = axisOf(
    today,
    shown.map((event) => instant(event.at)),
    from,
  );
  // All time still pages older rows in until the history is whole, so it
  // differs from every narrower zoom until then.
  const reach =
    zoom === "all" && !whole
      ? "older"
      : `${axis.range.start}:${axis.range.end}:${axis.far}:${shown.length}:${lane.length}`;
  return { from, shown, lane, axis, reach };
}
