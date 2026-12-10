// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import {
  axisOf,
  axisPct,
  BREAK_AT,
  clusterEvents,
  groupMarks,
  instant,
  isWeekly,
  isYearly,
  MARK_PX,
  pct,
  placeStops,
  rangeOf,
  TODAY_CLEAR_PX,
  tickLabelsShown,
  ticksOf,
} from "./standingtimeline.layout";

const day = (iso: string) => instant(iso);

describe("the axis's span", () => {
  it("runs from the first month's first day to the last month's last day", () => {
    const range = rangeOf([
      day("2026-06-03"),
      day("2026-09-30"),
      day("2026-08-13"),
    ]);
    expect(new Date(range.start).toISOString()).toBe(
      "2026-06-01T00:00:00.000Z",
    );
    expect(new Date(range.end).toISOString()).toBe("2026-09-30T00:00:00.000Z");
    expect(isWeekly(range)).toBe(false);
  });

  it("counts whole weeks for a record under six weeks old", () => {
    const range = rangeOf([day("2026-08-02"), day("2026-08-15")]);
    expect(new Date(range.start).toISOString()).toBe(
      "2026-08-01T00:00:00.000Z",
    );
    expect(new Date(range.end).toISOString()).toBe("2026-08-22T00:00:00.000Z");
    expect(isWeekly(range)).toBe(true);
  });

  it("counts two weeks at least, so a few days do not fill the line", () => {
    const range = rangeOf([day("2026-08-02"), day("2026-08-04")]);
    expect(new Date(range.end).toISOString()).toBe("2026-08-15T00:00:00.000Z");
  });

  it("reads a date alone as its UTC midnight", () => {
    expect(instant("2026-08-13")).toBe(Date.UTC(2026, 7, 13));
  });
});

describe("where a moment sits", () => {
  const range = { start: day("2026-08-01"), end: day("2026-08-11") };

  it("is its share of the span", () => {
    expect(pct(day("2026-08-06"), range)).toBe(50);
  });

  it("is held to the axis", () => {
    expect(pct(day("2026-07-01"), range)).toBe(0);
    expect(pct(day("2026-09-01"), range)).toBe(100);
  });
});

describe("the grid lines", () => {
  it("mark each month on a span of months", () => {
    const ticks = ticksOf(rangeOf([day("2026-06-03"), day("2026-09-30")]));
    expect(ticks.map((tick) => new Date(tick.at).getUTCMonth() + 1)).toEqual([
      6, 7, 8, 9,
    ]);
    expect(ticks[0]?.pct).toBe(0);
  });

  it("mark every other month past seven months", () => {
    const ticks = ticksOf(rangeOf([day("2026-03-01"), day("2026-11-30")]));
    expect(ticks.map((tick) => new Date(tick.at).getUTCMonth() + 1)).toEqual([
      3, 5, 7, 9, 11,
    ]);
  });

  it("mark each new year on a span of several years", () => {
    const range = rangeOf([day("2020-11-15"), day("2026-11-16")]);
    expect(isYearly(range)).toBe(true);
    expect(
      ticksOf(range).map((tick) => new Date(tick.at).toISOString()),
    ).toEqual(
      [2021, 2022, 2023, 2024, 2025, 2026].map(
        (year) => `${year}-01-01T00:00:00.000Z`,
      ),
    );
  });

  it("keep counting months up to two years", () => {
    expect(isYearly(rangeOf([day("2025-01-01"), day("2026-12-31")]))).toBe(
      false,
    );
  });

  it("mark each week on a span of weeks", () => {
    const ticks = ticksOf(rangeOf([day("2026-08-02"), day("2026-08-15")]));
    expect(ticks.map((tick) => new Date(tick.at).getUTCDate())).toEqual([
      1, 8, 15, 22,
    ]);
  });
});

describe("the room after today", () => {
  it("leaves a week at least, so today never stands on the axis's end", () => {
    const today = day("2026-10-21");
    const { range } = axisOf(today, [day("2026-10-02"), day("2026-10-20")]);
    expect(pct(today, range)).toBeLessThan(90);
  });

  it("still reaches the last date ahead", () => {
    const axis = axisOf(day("2026-08-13"), [
      day("2026-06-03"),
      day("2026-09-30"),
    ]);
    expect(new Date(axis.range.end).toISOString()).toBe(
      "2026-09-30T00:00:00.000Z",
    );
    expect(axis.far).toBeUndefined();
  });
});

describe("a date far ahead", () => {
  const today = day("2026-10-30");
  const recent = [day("2026-09-07"), day("2026-09-23")];
  const close = day("2029-08-29");

  it("does not stretch the axis: the span stays on the recent months", () => {
    const axis = axisOf(today, [...recent, close]);
    expect(new Date(axis.range.start).toISOString()).toBe(
      "2026-09-01T00:00:00.000Z",
    );
    expect(axis.range.end).toBeLessThan(day("2027-01-01"));
    expect(axis.far).toBe(close);
  });

  it("sits past the break at the right end, the dated span before it", () => {
    const axis = axisOf(today, [...recent, close]);
    expect(axisPct(close, axis)).toBe(100);
    expect(axisPct(axis.range.end, axis)).toBe(BREAK_AT);
    expect(axisPct(today, axis)).toBeLessThan(BREAK_AT);
    expect(axisPct(day("2026-09-23"), axis)).toBeGreaterThan(15);
  });

  it("keeps an instant late on the span's last day on the span", () => {
    const axis = axisOf(day("2026-10-30"), [
      day("2026-09-07"),
      day("2026-11-30T17:00:00Z"),
    ]);
    expect(axis.far).toBeUndefined();
    expect(axisPct(day("2026-11-30T17:00:00Z"), axis)).toBe(100);
  });

  it("is drawn to scale while it is no further ahead than the line looks back", () => {
    const axis = axisOf(today, [day("2025-10-01"), day("2027-06-30")]);
    expect(axis.far).toBeUndefined();
    expect(axisPct(day("2027-06-30"), axis)).toBe(
      pct(day("2027-06-30"), axis.range),
    );
  });
});

const CANVAS = 760;
describe("the events that share a marker", () => {
  it("are the ones closer than the cluster width, led by the most telling", () => {
    const groups = clusterEvents(
      [
        { pct: 10, kind: "done" },
        { pct: 11, kind: "late" },
        { pct: 12, kind: "done" },
        { pct: 40, kind: "done" },
      ],
      CANVAS,
    );
    expect(groups).toEqual([
      { members: [0, 1, 2], lead: 1 },
      { members: [3], lead: 3 },
    ]);
  });

  it("lead with the latest of events of one kind", () => {
    const [group] = clusterEvents(
      [
        { pct: 50, kind: "done" },
        { pct: 51, kind: "done" },
      ],
      CANVAS,
    );
    expect(group?.lead).toBe(1);
  });

  it("lead with the longest-owed of late promises, which opens the overdue stretch", () => {
    const [group] = clusterEvents(
      [
        { pct: 50, kind: "late" },
        { pct: 51, kind: "late" },
      ],
      CANVAS,
    );
    expect(group?.lead).toBe(0);
  });

  it("lead with a deal's outcome over a late promise or the last contact", () => {
    const [group] = clusterEvents(
      [
        { pct: 50, kind: "late" },
        { pct: 51, kind: "end", decided: true },
        { pct: 52, kind: "last" },
      ],
      CANVAS,
    );
    expect(group?.lead).toBe(1);
  });
});

describe("the grid-line labels", () => {
  it("are all drawn when the lines are far apart", () => {
    const ticks = [0, 25, 50, 75].map((at) => ({ pct: at, chars: 8 }));
    expect(tickLabelsShown(ticks, 760)).toEqual([true, true, true, true]);
  });

  it("give up the axis's end, which hangs left, when it would run into the label before", () => {
    const ticks = [
      { pct: 80, chars: 8 },
      { pct: 100, chars: 7 },
    ];
    expect(tickLabelsShown(ticks, 400)).toEqual([true, false]);
  });

  it("give way to a later label that names its year", () => {
    const ticks = [
      { pct: 0, chars: 12, namesYear: true },
      { pct: 33, chars: 9 },
      { pct: 50, chars: 12, namesYear: true },
    ];
    expect(tickLabelsShown(ticks, 300)).toEqual([true, false, true]);
  });

  it("keep a plain label when the year label it gives way to cannot fit either", () => {
    const ticks = [
      { pct: 0, chars: 10, namesYear: true },
      { pct: 44, chars: 12, namesYear: true },
      { pct: 78, chars: 9 },
      { pct: 95, chars: 12, namesYear: true },
    ];
    expect(tickLabelsShown(ticks, 300)).toEqual([true, true, true, false]);
  });
});

describe("the mark lane", () => {
  const canvas = 760;

  it("keeps every chip at least a chip's width from the next", () => {
    const groups = groupMarks([5, 6, 7, 20, 21, 40, 41, 42, 60], canvas, 90);
    groups.slice(1).forEach((group, index) => {
      expect(group.px - (groups[index]?.px ?? 0)).toBeGreaterThanOrEqual(
        MARK_PX,
      );
    });
  });

  it("shares one chip between marks closer than a chip, standing where the oldest does", () => {
    const [first, second] = groupMarks([10, 10.5, 30], canvas, 90);
    expect(first?.members).toEqual([0, 1]);
    expect(first?.px).toBeCloseTo(76, 0);
    expect(second?.members).toEqual([2]);
  });

  it("holds marks near Today back from its pill", () => {
    const now = 80;
    const groups = groupMarks([60, 78, 79.5], canvas, now);
    const nowPx = (now / 100) * canvas;
    groups.forEach((group) => {
      expect(group.px).toBeLessThanOrEqual(nowPx - TODAY_CLEAR_PX);
    });
    expect(groups.at(-1)?.members).toEqual([1, 2]);
  });

  it("lets chips that count their marks share one rather than touch", () => {
    const groups = groupMarks([10, 10.5, 13.5, 14], canvas, 90);
    expect(groups).toHaveLength(1);
    expect(groups[0]?.members).toEqual([0, 1, 2, 3]);
  });

  it("keeps a lone chip apart from a counting one when there is room", () => {
    const groups = groupMarks([10, 10.5, 16], canvas, 90);
    expect(groups.map((group) => group.members)).toEqual([[0, 1], [2]]);
  });

  it("keeps a mark at the axis's start on the canvas", () => {
    expect(groupMarks([0], canvas, 90)[0]?.px).toBe(MARK_PX / 2);
  });

  it("draws nothing for no marks", () => {
    expect(groupMarks([], canvas, 90)).toEqual([]);
  });
});

describe("the stop labels", () => {
  it("centres a label over its point", () => {
    expect(placeStops([{ px: 100, widths: [60] }], 760)).toEqual([
      { left: 70, wording: 0 },
    ]);
  });

  it("reads a crowded label on from its point rather than over its neighbour", () => {
    const [, next] = placeStops(
      [
        { px: 100, widths: [60] },
        { px: 150, widths: [80] },
      ],
      760,
    );
    expect(next).toEqual({ left: 142, wording: 0 });
  });

  it("leaves off a label with no room in any wording, never cutting it", () => {
    const [, next] = placeStops(
      [
        { px: 100, widths: [60] },
        { px: 120, widths: [80, 30] },
      ],
      760,
    );
    expect(next).toBeNull();
  });

  it("keeps a label at the axis's end on the canvas", () => {
    expect(placeStops([{ px: 750, widths: [60] }], 760)[0]?.left).toBe(700);
  });

  it("moves a more telling label off its centre when that names one more", () => {
    const [first, second] = placeStops(
      [
        { px: 100, widths: [120] },
        { px: 150, widths: [60] },
      ],
      760,
    );
    expect(first).toEqual({ left: 0, wording: 0 });
    expect(second).toEqual({ left: 142, wording: 0 });
  });

  it("never shortens a more telling label to name a less telling one", () => {
    const [first, second] = placeStops(
      [
        { px: 100, widths: [190, 40] },
        { px: 120, widths: [60] },
      ],
      760,
    );
    expect(first?.wording).toBe(0);
    expect(second).toBeNull();
  });

  it("names no more than the limit", () => {
    const places = placeStops(
      [100, 300, 500].map((px) => ({ px, widths: [40] })),
      760,
      2,
    );
    expect(places.filter(Boolean)).toHaveLength(2);
    expect(places[2]).toBeNull();
  });
});
