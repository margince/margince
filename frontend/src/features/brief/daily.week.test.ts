// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import {
  type CalendarMeeting,
  calendarClearToday,
  calendarDays,
  calendarSpan,
  meetingsToday,
  nextMeeting,
  overlapping,
} from "./daily.week.range";

const ZONE = "Europe/Berlin";

const meeting = (
  id: string,
  at: string,
  minutes: number | null = 30,
): CalendarMeeting => ({ id, at, precision: "instant", title: id, minutes });

describe("calendarSpan", () => {
  it("reaches two working days back and four ahead, over a weekend", () => {
    // A Wednesday: Monday back, the next Tuesday ahead.
    expect(calendarSpan("2026-12-16")).toEqual({
      first: "2026-12-14",
      last: "2026-12-22",
    });
  });
});

describe("calendarDays", () => {
  it("leaves every day but today unread until the range answers", () => {
    const home = [meeting("h1", "2026-12-16T09:00:00Z")];
    const days = calendarDays("2026-12-16", ZONE, home, undefined);
    expect(days.map((day) => day.day)).toEqual([
      "2026-12-14",
      "2026-12-15",
      "2026-12-16",
      "2026-12-17",
      "2026-12-18",
      "2026-12-21",
      "2026-12-22",
    ]);
    expect(days.filter((day) => day.meetings === null)).toHaveLength(6);
    expect(days[2]?.meetings?.map((m) => m.id)).toEqual(["h1"]);
  });

  it("groups by the viewer's day and shows a weekend only when it holds one", () => {
    const days = calendarDays("2026-12-16", ZONE, [], {
      cutAt: undefined,
      diary: "connected",
      stale: false,
      meetings: [
        // 23:30 UTC on the 14th is already the 15th in Berlin.
        meeting("late", "2026-12-14T23:30:00Z"),
        meeting("sat", "2026-12-19T10:00:00Z"),
      ],
    });
    expect(
      days.find((day) => day.day === "2026-12-15")?.meetings?.[0]?.id,
    ).toBe("late");
    expect(days.find((day) => day.day === "2026-12-14")?.meetings).toEqual([]);
    expect(days.map((day) => day.day)).toContain("2026-12-19");
    expect(days.map((day) => day.day)).not.toContain("2026-12-20");
  });

  it("does not count the days a cut page did not finish", () => {
    const days = calendarDays("2026-12-16", ZONE, [], {
      cutAt: Date.parse("2026-12-17T09:00:00Z"),
      diary: "connected",
      stale: false,
      meetings: [meeting("a", "2026-12-17T09:00:00Z")],
    });
    expect(days.find((day) => day.day === "2026-12-16")?.meetings).toEqual([]);
    expect(days.find((day) => day.day === "2026-12-17")?.meetings).toBeNull();
    expect(days.find((day) => day.day === "2026-12-22")?.meetings).toBeNull();
  });

  it("keeps today's meetings already begun once the range answers", () => {
    const later = meeting("later", "2026-12-16T15:00:00Z");
    const days = calendarDays("2026-12-16", ZONE, [later], {
      cutAt: undefined,
      diary: "connected",
      stale: false,
      meetings: [meeting("early", "2026-12-16T07:00:00Z"), later],
    });
    expect(
      days.find((day) => day.day === "2026-12-16")?.meetings?.map((m) => m.id),
    ).toEqual(["early", "later"]);
  });

  it("reads an empty day as unknown when no calendar feeds the list", () => {
    const days = calendarDays("2026-12-16", ZONE, undefined, {
      cutAt: undefined,
      diary: "not_connected",
      stale: false,
      meetings: [meeting("saved", "2026-12-17T09:00:00Z")],
    });
    expect(days.find((day) => day.day === "2026-12-15")?.meetings).toBeNull();
    expect(
      days.find((day) => day.day === "2026-12-17")?.meetings?.[0]?.id,
    ).toBe("saved");
  });
});

describe("nextMeeting", () => {
  const dayOnly = (id: string, day: string): CalendarMeeting => ({
    id,
    at: `${day}T00:00:00Z`,
    precision: "day",
    title: id,
    minutes: null,
  });
  const now = Date.parse("2026-12-16T12:00:00Z");

  it("never picks a dated meeting of today or a day gone by", () => {
    const days = calendarDays("2026-12-16", ZONE, [], {
      cutAt: undefined,
      diary: "connected",
      stale: false,
      meetings: [
        dayOnly("offsite", "2026-12-15"),
        dayOnly("holiday", "2026-12-16"),
        meeting("call", "2026-12-17T09:00:00Z"),
      ],
    });
    expect(nextMeeting(days, "2026-12-16", now)?.id).toBe("call");
  });

  it("picks a dated meeting from tomorrow on", () => {
    const days = calendarDays("2026-12-16", ZONE, [], {
      cutAt: undefined,
      diary: "connected",
      stale: false,
      meetings: [dayOnly("fair", "2026-12-17")],
    });
    expect(nextMeeting(days, "2026-12-16", now)?.id).toBe("fair");
  });
});

describe("overlapping", () => {
  it("marks a meeting that starts before an earlier one ends", () => {
    const clash = overlapping([
      meeting("a", "2026-12-16T10:00:00Z", 60),
      meeting("b", "2026-12-16T10:15:00Z", 30),
      meeting("c", "2026-12-16T11:00:00Z", null),
      meeting("d", "2026-12-16T11:30:00Z", 30),
    ]);
    expect([...clash]).toEqual(["b"]);
  });
});

describe("calendarClearToday", () => {
  const read = (
    more: Partial<Parameters<typeof calendarDays>[3] & object>,
  ) => ({
    cutAt: undefined,
    diary: "connected" as const,
    stale: false,
    meetings: [],
    ...more,
  });

  it("calls a connected calendar clear only on a fresh, whole read with no meeting today", () => {
    expect(calendarClearToday(read({}), "2026-12-16", ZONE)).toBe(true);
    const early = meeting("early", "2026-12-16T07:00:00Z");
    expect(
      calendarClearToday(read({ meetings: [early] }), "2026-12-16", ZONE),
    ).toBe(false);
    expect(calendarClearToday(read({ stale: true }), "2026-12-16", ZONE)).toBe(
      false,
    );
    expect(
      calendarClearToday(read({ diary: "not_connected" }), "2026-12-16", ZONE),
    ).toBe(false);
    expect(calendarClearToday("failed", "2026-12-16", ZONE)).toBe(false);
  });
});

describe("a cut page", () => {
  it("leaves a day unread while a dated meeting of it may be on the next page", () => {
    // In Kiritimati, 11:00 UTC on the 10th is already the 11th. A dated
    // meeting of the 10th is stored on its UTC day, so it may come later.
    const days = calendarDays("2026-06-08", "Pacific/Kiritimati", [], {
      cutAt: Date.parse("2026-06-10T11:00:00Z"),
      diary: "connected",
      stale: false,
      meetings: [],
    });
    expect(days.find((day) => day.day === "2026-06-09")?.meetings).toEqual([]);
    expect(days.find((day) => day.day === "2026-06-10")?.meetings).toBeNull();
  });
});

describe("meetingsToday", () => {
  const range = {
    cutAt: undefined,
    diary: "connected" as const,
    stale: false,
    meetings: [
      meeting("held", "2026-12-16T07:00:00Z"),
      meeting("next", "2026-12-16T15:00:00Z"),
      meeting("tomorrow", "2026-12-17T15:00:00Z"),
    ],
  };

  it("counts the day's meetings once, those already held too", () => {
    const home = [{ id: "next" }, { id: "fresh" }];
    expect(meetingsToday(range, "2026-12-16", ZONE, home)).toBe(3);
  });

  it("gives no count while the calendar has not said", () => {
    expect(meetingsToday("failed", "2026-12-16", ZONE, [])).toBeUndefined();
    expect(
      meetingsToday(
        { ...range, diary: undefined, meetings: [] },
        "2026-12-16",
        ZONE,
        [{ id: "next" }],
      ),
    ).toBeUndefined();
  });
});
