// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ActivityMoment, activityPlacedAt } from "../format/activitywhen";
import {
  instantAtWallClock,
  startOfDayInZone,
  wallClockTime,
} from "../format/timezone";
import type { TimelineMark } from "./standingtimeline";
import { pct, type TimelineRange } from "./standingtimeline.layout";

// `precision: "day"` has no hour; `late` is before today or overdue.
export type DayMark = TimelineMark &
  Readonly<{ side: "ours" | "theirs"; late?: boolean }>;

const HOUR_MS = 3_600_000;
const MINUTE_MS = 60_000;
const DAY_FROM = 8;
const DAY_TO = 20;
const NARROW_HOURS = 6;

// Hours are counted on the instant. A wall hour a DST switch repeats stands
// twice, and one it skips not at all.
function hourFloor(at: number, zone: string): number {
  const minute = Number(wallClockTime(at, zone).slice(3));
  return at - (at % MINUTE_MS) - minute * MINUTE_MS;
}

function hourCeil(at: number, zone: string): number {
  const floor = hourFloor(at, zone);
  return floor === at ? at : floor + HOUR_MS;
}

export function dayScale(
  day: string,
  now: number,
  zone: string,
  timed: readonly ActivityMoment[],
  narrow: boolean,
): TimelineRange {
  const dayStart = Date.parse(startOfDayInZone(day, zone));
  const dayEnd = Date.parse(startOfDayInZone(day, zone, 1));
  const clock = Math.min(Math.max(now, dayStart), dayEnd - 1);
  if (narrow) {
    const span = (NARROW_HOURS + 1) * HOUR_MS;
    const end = Math.min(hourFloor(clock, zone) + span, dayEnd);
    return { start: end - span, end };
  }
  const moments = [
    instantAtWallClock(day, DAY_FROM * HOUR_MS, zone),
    instantAtWallClock(day, DAY_TO * HOUR_MS, zone),
    clock,
    ...timed
      .map((moment) => Date.parse(activityPlacedAt(moment, zone)))
      .filter((at) => at >= dayStart && at < dayEnd),
  ];
  return {
    start: hourFloor(Math.min(...moments), zone),
    end: Math.min(hourCeil(Math.max(...moments), zone), dayEnd),
  };
}

export function hourTicks(
  range: TimelineRange,
  zone: string,
): { at: number; hour: number; pct: number }[] {
  const count = Math.floor((range.end - range.start) / HOUR_MS) + 1;
  return Array.from({ length: count }, (_, index) => {
    const at = range.start + index * HOUR_MS;
    const hour = Number(wallClockTime(at, zone).slice(0, 2));
    return { at, hour, pct: pct(at, range) };
  });
}

export const onTheClock = (item: DayMark): boolean =>
  !item.late && item.precision !== "day";

export function dayPlaces(
  items: readonly DayMark[],
  range: TimelineRange,
): {
  late: DayMark[];
  earlier: DayMark[];
  drawn: DayMark[];
  later: DayMark[];
  anyTime: DayMark[];
} {
  const timed = items
    .filter(onTheClock)
    .sort((a, b) => Date.parse(a.at) - Date.parse(b.at));
  const at = (item: DayMark) => Date.parse(item.at);
  return {
    late: items.filter((item) => item.late),
    earlier: timed.filter((item) => at(item) < range.start),
    drawn: timed.filter(
      (item) => at(item) >= range.start && at(item) <= range.end,
    ),
    later: timed.filter((item) => at(item) > range.end),
    anyTime: items.filter((item) => !item.late && item.precision === "day"),
  };
}

export function spentBy(members: readonly DayMark[], now: number): boolean {
  return members.every((member) => Date.parse(member.at) < now);
}

// Half the row's gap: the edge groups' own targets start past it.
const EDGE_AIR_PX = 4;

export function touchReach(
  pxs: readonly number[],
  at: number,
  canvasPx: number,
  targetPx: number,
): readonly [number, number] {
  const here = pxs[at] ?? 0;
  const before =
    at > 0 ? (here - (pxs[at - 1] ?? here)) / 2 : here + EDGE_AIR_PX;
  const after =
    at < pxs.length - 1
      ? ((pxs[at + 1] ?? here) - here) / 2
      : canvasPx - here + EDGE_AIR_PX;
  return [Math.min(targetPx / 2, before), Math.min(targetPx / 2, after)];
}

const LABEL_GAP_PX = 8;

export function hourLabelsShown(
  labels: readonly Readonly<{ px: number; width: number }>[],
  canvasPx: number,
  taken: readonly (readonly [number, number])[],
): (number | null)[] {
  let reached = Number.NEGATIVE_INFINITY;
  return labels.map(({ px, width }) => {
    const left = Math.min(Math.max(px - width / 2, 0), canvasPx - width);
    const right = left + width;
    const clear =
      left >= reached + LABEL_GAP_PX &&
      taken.every(
        ([start, end]) =>
          right + LABEL_GAP_PX <= start || left >= end + LABEL_GAP_PX,
      );
    if (!clear || left < 0) {
      return null;
    }
    reached = right;
    return left;
  });
}
