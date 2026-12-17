// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type ActivityMoment,
  activityHasBegun,
  activityPlacedAt,
} from "../format/activitywhen";
import type {
  TimelineEvent,
  TimelineGap,
  TimelineMark,
} from "./standingtimeline";
import { axisOf, instant } from "./standingtimeline.layout";
import type { ChipSpot, markerSpots } from "./standingtimeline.marks";
import { type TimelineZoom, zoomStart } from "./standingtimeline.zoom";

/** Where an event or mark stands on the axis: an instant at its time, a day
 *  at its start in the record zone, the rule its callers place theirs by. */
export function placed(moment: ActivityMoment, record: string): number {
  return Date.parse(activityPlacedAt(moment, record));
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
    record,
    canvasPx,
    pctOf,
  }: Readonly<{
    today: number;
    record: string;
    canvasPx: number;
    pctOf: (moment: ActivityMoment) => number;
  }>,
) {
  const overdue = shown.find(
    (event) => event.kind === "late" && placed(event, record) <= today,
  );
  if (!overdue) {
    return undefined;
  }
  const spot = spots.find(({ members }) =>
    members.some((index) => markers[index] === overdue),
  );
  return {
    key: overdue.key,
    pct: spot && canvasPx > 0 ? (spot.px / canvasPx) * 100 : pctOf(overdue),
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
  const at = (moment: ActivityMoment) => placed(moment, record);
  const from = zoomStart(zoom, today, [...events.map(at), ...begun]);
  const shown = events
    .filter((event) => at(event) >= from)
    .sort((a, b) => at(a) - at(b));
  const lane = marks
    .filter(
      (mark) =>
        at(mark) >= from &&
        activityHasBegun(mark.at, mark.precision, today, record),
    )
    .sort((a, b) => at(a) - at(b));
  const axis = axisOf(today, shown.map(at), from);
  // All time still pages older rows in until the history is whole, so it
  // differs from every narrower zoom until then.
  const reach =
    zoom === "all" && !whole
      ? "older"
      : `${axis.range.start}:${axis.range.end}:${axis.far}:${shown.length}:${lane.length}`;
  return { from, shown, lane, axis, reach };
}

// Where a named event's leader lands: on the chip that holds its logged items.
// That chip stands at its group's oldest day, not the event's own.
export function chipAnchors(
  shown: readonly TimelineEvent[],
  lane: readonly TimelineMark[],
  chips: readonly ChipSpot[],
): ReadonlyMap<string, number> {
  const pxOfMark = new Map<string, number>();
  for (const chip of chips) {
    for (const index of chip.members) {
      const mark = lane[index];
      if (mark) {
        pxOfMark.set(mark.key, chip.px);
      }
    }
  }
  const anchors = new Map<string, number>();
  // An event drawn as a marker stands at its own day, whatever chip holds
  // some of its logged items.
  const markers = new Set(unchipped(shown, lane));
  for (const event of shown.filter((one) => !markers.has(one))) {
    const px = event.activityIds
      ?.map((id) => pxOfMark.get(id))
      .find((at) => at !== undefined);
    if (px !== undefined) {
      anchors.set(event.key, px);
    }
  }
  return anchors;
}
