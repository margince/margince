// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  dayInZone,
  instantAtWallClock,
  startOfDayInZone,
  wallClockTime,
} from "../format/timezone";
import type { TimelineMark } from "./standingtimeline";
import { instant, pct, type TimelineRange } from "./standingtimeline.layout";

/** An item on today's plan: `precision: "day"` has no hour, and `late` is
 *  before today or overdue. */
export type DayMark = TimelineMark &
  Readonly<{ side: "ours" | "theirs"; late?: boolean }>;

const HOUR_MS = 3_600_000;
// The working day the scale shows when nothing falls outside it.
const DAY_FROM = 8;
const DAY_TO = 20;
/** How far past now a narrow stage looks, in hours. */
export const NARROW_HOURS = 6;

/** The hours a day's scale shows, `from` and `to` whole wall-clock hours. */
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

/** Wide: 08:00 to 20:00, widened to now and to the day's timed items.
 *  Narrow: the hour now falls in and the six after it. */
export function dayScale(
  now: number,
  zone: string,
  timed: readonly number[],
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

// Late wins over an hour or none.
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
      .sort((a, b) => instant(a.at) - instant(b.at)),
  };
}

export function spentBy(members: readonly DayMark[], now: number): boolean {
  return members.every((member) => instant(member.at) < now);
}

// The air an hour's name keeps from the one before it and from now's time.
const LABEL_GAP_PX = 8;

/** Each hour's name centred on it, or left off (`null`) where it would
 *  touch the name before it or a span in `taken`; its tick stays. */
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
