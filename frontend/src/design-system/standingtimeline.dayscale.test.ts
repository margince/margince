// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import type { ActivityMoment } from "../format/activitywhen";
import { UTC_ZONE } from "../format/timezone";
import {
  type DayMark,
  dayPlaces,
  dayScale,
  hourLabelsShown,
  hourTicks,
  spentBy,
  touchReach,
} from "./standingtimeline.dayscale";
import { groupMarks, pct } from "./standingtimeline.layout";

const ZONE = UTC_ZONE;
const DAY = "2026-12-15";
const NOW = Date.parse("2026-12-15T10:40:00Z");
const at = (time: string) => Date.parse(`2026-12-15T${time}:00Z`);
const timed = (time: string): ActivityMoment => ({
  at: `2026-12-15T${time}:00Z`,
  precision: "instant",
});

const item = (over: Partial<DayMark> & Pick<DayMark, "key">): DayMark => ({
  at: "2026-12-15T12:00:00Z",
  precision: "instant",
  kind: "task",
  side: "ours",
  what: "Task",
  title: "Send the offer",
  when: "13:00",
  ...over,
});

describe("the hours a day's scale shows", () => {
  it("is 08:00 to 20:00 when nothing falls outside it", () => {
    expect(dayScale(DAY, NOW, ZONE, [timed("13:00")], false)).toEqual({
      start: at("08:00"),
      end: at("20:00"),
    });
  });

  it("widens to whole hours around the earliest and latest timed item", () => {
    expect(
      dayScale(DAY, NOW, ZONE, [timed("07:30"), timed("20:15")], false),
    ).toEqual({ start: at("07:00"), end: at("21:00") });
  });

  it("ignores a timed item on another day", () => {
    const tomorrow: ActivityMoment = {
      at: "2026-12-16T05:00:00Z",
      precision: "instant",
    };
    expect(dayScale(DAY, NOW, ZONE, [tomorrow], false).start).toBe(at("08:00"));
  });

  it("widens to now, so the now-line is always on it", () => {
    const late = Date.parse("2026-12-15T21:30:00Z");
    expect(dayScale(DAY, late, ZONE, [], false).end).toBe(at("22:00"));
  });

  it("narrow, shows the hour now falls in and six past it", () => {
    expect(dayScale(DAY, NOW, ZONE, [], true)).toEqual({
      start: at("10:00"),
      end: at("17:00"),
    });
    const evening = Date.parse("2026-12-15T21:30:00Z");
    expect(dayScale(DAY, evening, ZONE, [], true)).toEqual({
      start: at("17:00"),
      end: Date.parse("2026-12-16T00:00:00Z"),
    });
  });

  it("ends at the plan's midnight when the clock has run past its day", () => {
    const tomorrow = Date.parse("2026-12-16T09:00:00Z");
    expect(dayScale(DAY, tomorrow, ZONE, [], true).end).toBe(
      Date.parse("2026-12-16T00:00:00Z"),
    );
  });

  it("ticks every whole hour from end to end", () => {
    const ticks = hourTicks(dayScale(DAY, NOW, ZONE, [], false), ZONE);
    expect(ticks.map((tick) => tick.hour)).toEqual([
      8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20,
    ]);
    expect(ticks[0]?.pct).toBe(0);
    expect(ticks.at(-1)?.pct).toBe(100);
    expect(ticks[6]?.pct).toBe(50);
  });
});

describe("an hours scale across a DST switch", () => {
  const BERLIN = "Europe/Berlin";

  it("keeps apart the two 02:30s of the night the clocks go back", () => {
    const summer = "2026-10-25T00:30:00Z";
    const winter = "2026-10-25T01:30:00Z";
    const range = dayScale(
      "2026-10-25",
      Date.parse("2026-10-25T09:00:00Z"),
      BERLIN,
      [summer, winter].map((when) => ({ at: when, precision: "instant" })),
      false,
    );
    expect(range.start).toBe(Date.parse("2026-10-25T00:00:00Z"));
    expect(pct(Date.parse(summer), range)).toBeLessThan(
      pct(Date.parse(winter), range),
    );
    expect(
      hourTicks(range, BERLIN)
        .slice(0, 4)
        .map((tick) => tick.hour),
    ).toEqual([2, 2, 3, 4]);
  });

  it("skips the hour the clocks jump over", () => {
    const range = dayScale(
      "2026-03-29",
      Date.parse("2026-03-29T00:30:00Z"),
      BERLIN,
      [],
      false,
    );
    expect(
      hourTicks(range, BERLIN)
        .slice(0, 3)
        .map((tick) => tick.hour),
    ).toEqual([1, 3, 4]);
  });
});

describe("where a day's items stand", () => {
  it("puts a late item in the late stack whatever its hour", () => {
    const range = { start: at("08:00"), end: at("20:00") };
    const places = dayPlaces(
      [
        item({ key: "late", late: true }),
        item({ key: "untimed-late", late: true, precision: "day" }),
        item({ key: "any", precision: "day", at: "2026-12-15" }),
        item({ key: "b", at: "2026-12-15T15:15:00Z" }),
        item({ key: "a", at: "2026-12-15T12:00:00Z" }),
      ],
      range,
    );
    expect(places.late.map((m) => m.key)).toEqual(["late", "untimed-late"]);
    expect(places.anyTime.map((m) => m.key)).toEqual(["any"]);
    expect(places.drawn.map((m) => m.key)).toEqual(["a", "b"]);
  });

  it("gathers timed items before the scale's start and past its end at the edges", () => {
    const range = { start: at("10:00"), end: at("17:00") };
    const places = dayPlaces(
      [
        item({ key: "done", at: "2026-12-15T09:00:00Z" }),
        item({ key: "on", at: "2026-12-15T12:00:00Z" }),
        item({ key: "next", at: "2026-12-15T18:00:00Z" }),
      ],
      range,
    );
    expect(places.earlier.map((m) => m.key)).toEqual(["done"]);
    expect(places.drawn.map((m) => m.key)).toEqual(["on"]);
    expect(places.later.map((m) => m.key)).toEqual(["next"]);
  });

  it("dims a chip only once now has passed every item it holds", () => {
    const early = item({ key: "a", at: "2026-12-15T09:00:00Z" });
    const later = item({ key: "b", at: "2026-12-15T10:50:00Z" });
    expect(spentBy([early], NOW)).toBe(true);
    expect(spentBy([early, later], NOW)).toBe(false);
  });
});

describe("the merge rule on an hours scale", () => {
  const groupsAt = (canvasPx: number, times: string[], narrow = false) => {
    const range = dayScale(DAY, NOW, ZONE, times.map(timed), narrow);
    return groupMarks(
      times.map((time) => pct(at(time), range)),
      canvasPx,
      Number.POSITIVE_INFINITY,
    );
  };

  it("keeps the 13:00 and 16:15 meetings apart at desktop and tablet widths", () => {
    expect(groupsAt(900, ["13:00", "16:15"])).toHaveLength(2);
    expect(groupsAt(560, ["13:00", "16:15"])).toHaveLength(2);
  });

  it("keeps them apart on a phone's six hours too", () => {
    expect(groupsAt(300, ["13:00", "16:15"], true)).toHaveLength(2);
  });

  it("merges two items closer than a press target into one chip", () => {
    expect(groupsAt(560, ["13:00", "13:10"])).toEqual([
      expect.objectContaining({ members: [0, 1] }),
    ]);
  });

  it("draws an item past now as well as one behind it", () => {
    const [chip] = groupsAt(560, ["19:30"]);
    expect(chip?.px).toBeGreaterThan(500);
  });
});

describe("a finger's target on the hours scale", () => {
  it("reaches 22px each side of a chip with room around it", () => {
    expect(touchReach([100, 200], 0, 300, 44)).toEqual([22, 22]);
  });

  it("splits the gap with a neighbour, so a press goes to the nearer chip", () => {
    expect(touchReach([100, 124], 0, 300, 44)).toEqual([22, 12]);
    expect(touchReach([100, 124], 1, 300, 44)).toEqual([12, 22]);
  });

  it("stops just past the stage's ends, short of the edge groups", () => {
    expect(touchReach([0], 0, 300, 44)).toEqual([4, 22]);
    expect(touchReach([298], 0, 300, 44)).toEqual([22, 6]);
  });
});

describe("which hour names are drawn", () => {
  it("leaves off a name that would touch the one before it", () => {
    const lefts = hourLabelsShown(
      [
        { px: 0, width: 20 },
        { px: 20, width: 20 },
        { px: 50, width: 20 },
      ],
      200,
      [],
    );
    expect(lefts).toEqual([0, null, 40]);
  });

  it("gives way to now's time on the foot", () => {
    expect(hourLabelsShown([{ px: 100, width: 20 }], 200, [[95, 130]])).toEqual(
      [null],
    );
  });

  it("holds the last name inside the canvas", () => {
    expect(hourLabelsShown([{ px: 200, width: 20 }], 200, [])).toEqual([180]);
  });
});
