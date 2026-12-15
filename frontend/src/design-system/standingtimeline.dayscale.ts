// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ActivityMoment, activityPlacedAt } from "../format/activitywhen";
import {
  dayInZone,
  instantAtWallClock,
  startOfDayInZone,
  wallClockTime,
} from "../format/timezone";
import type { TimelineMark } from "./standingtimeline";
import { instant, pct, type TimelineRange } from "./standingtimeline.layout";

// `precision: "day"` has no hour; `late` is before today or overdue.
export type DayMark = TimelineMark &
  Readonly<{ side: "ours" | "theirs"; late?: boolean }>;

const HOUR_MS = 3_600_000;
const DAY_FROM = 8;
const DAY_TO = 20;
export const NARROW_HOURS = 6;

export type DayScale = Readonly<{
  day: string;
  from: number;
  to: number;
  range: TimelineRange;
}>;

export function wallHour(at: number, zone: string): number {
  const [hour = 0, minute = 0] = wallClockTime(at, zone).split(":").map(Number);
  return hour + minute / 60;
}

function hourAt(day: string, hour: number, zone: string): number {
  return hour >= 24
    ? instant(startOfDayInZone(day, zone, 1))
    : instantAtWallClock(day, hour * HOUR_MS, zone);
}

export function dayScale(
  now: number,
  zone: string,
  timed: readonly ActivityMoment[],
  narrow: boolean,
): DayScale {
  const day = dayInZone(now, zone);
  const nowHour = wallHour(now, zone);
  let from: number;
  let to: number;
  if (narrow) {
    to = Math.min(Math.floor(nowHour) + NARROW_HOURS + 1, 24);
    from = to - NARROW_HOURS - 1;
  } else {
    const hours = timed
      .map((moment) => instant(activityPlacedAt(moment, zone)))
      .filter((at) => dayInZone(at, zone) === day)
      .map((at) => wallHour(at, zone));
    from = Math.floor(Math.min(DAY_FROM, nowHour, ...hours));
    to = Math.min(Math.ceil(Math.max(DAY_TO, nowHour, ...hours)), 24);
  }
  return {
    day,
    from,
    to,
    range: { start: hourAt(day, from, zone), end: hourAt(day, to, zone) },
  };
}

export function hourTicks(
  scale: DayScale,
  zone: string,
): { hour: number; pct: number }[] {
  return Array.from({ length: scale.to - scale.from + 1 }, (_, index) => {
    const hour = scale.from + index;
    return { hour, pct: pct(hourAt(scale.day, hour, zone), scale.range) };
  });
}

export function dayPlaces(items: readonly DayMark[]): {
  late: DayMark[];
  anyTime: DayMark[];
  timed: DayMark[];
} {
  return {
    late: items.filter((item) => item.late),
    anyTime: items.filter((item) => !item.late && item.precision === "day"),
    timed: items
      .filter((item) => !item.late && item.precision !== "day")
      .sort((a, b) => Date.parse(a.at) - Date.parse(b.at)),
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
