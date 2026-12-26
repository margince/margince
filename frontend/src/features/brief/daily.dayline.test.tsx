/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { UTC_ZONE } from "../../format/timezone";
import { ViewerZoneProvider } from "../../lib/viewerzone";
import { DayLine } from "./daily.dayline";
import type { CalendarMeeting } from "./daily.week.range";

afterEach(cleanup);

const at = (time: string, over: Partial<CalendarMeeting> = {}) =>
  ({
    id: time,
    at: `2026-12-28T${time}:00Z`,
    precision: "instant",
    title: time,
    minutes: 60,
    ...over,
  }) as CalendarMeeting;

function marks(meetings: readonly CalendarMeeting[] | null, nextId?: string) {
  const { container } = render(
    <ViewerZoneProvider zone={UTC_ZONE}>
      <DayLine
        meetings={meetings}
        nextId={nextId}
        now={Date.parse("2026-12-28T10:00:00Z")}
      />
    </ViewerZoneProvider>,
  );
  const line = container.querySelector("svg");
  if (!line) throw new Error("no line drawn");
  return { line, rects: [...line.querySelectorAll("rect")] };
}

it("marks each meeting where it stands between seven and seven", () => {
  const { rects } = marks([at("09:00"), at("13:30", { minutes: 90 })], "13:30");
  expect(
    rects.map((r) => [r.getAttribute("x"), r.getAttribute("width")]),
  ).toEqual([
    ["120", "60"],
    ["390", "90"],
  ]);
  expect(rects.map((r) => r.hasAttribute("data-past"))).toEqual([true, false]);
  expect(rects[1]?.hasAttribute("data-next")).toBe(true);
});

it("keeps an early, a late and a short meeting on the line", () => {
  const { rects } = marks([
    at("05:00"),
    at("21:00"),
    at("11:00", { minutes: 5 }),
  ]);
  for (const mark of rects) {
    const x = Number(mark.getAttribute("x"));
    const width = Number(mark.getAttribute("width"));
    expect(x).toBeGreaterThanOrEqual(0);
    expect(width).toBeGreaterThanOrEqual(15);
    expect(x + width).toBeLessThanOrEqual(720);
  }
});

it("raises a meeting that starts into another, and draws no mark for a day without a time", () => {
  const { rects } = marks([
    at("09:00"),
    at("09:30"),
    at("12:00", { precision: "day" }),
  ]);
  expect(rects).toHaveLength(2);
  // The one that starts into the other is raised.
  expect(rects.map((r) => r.hasAttribute("data-clash"))).toEqual([false, true]);
});

it("breaks the line of a day that was not read, and not of an empty one", () => {
  expect(marks(null).line.hasAttribute("data-unread")).toBe(true);
  expect(marks([]).line.hasAttribute("data-unread")).toBe(false);
});
