// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { snoozeChoices } from "./tasksnooze";

const BERLIN = "Europe/Berlin";
const NOW = new Date("2026-12-31T09:00:00Z");

const daysOf = (task: Parameters<typeof snoozeChoices>[0], now = NOW) =>
  snoozeChoices(task, BERLIN, now).map(({ key, day }) => [key, day]);

describe("the quick moves of a task", () => {
  it("counts a late task and a task with no date from today", () => {
    const fromToday = [
      ["tomorrow", "2027-01-01"],
      ["nextWeek", "2027-01-07"],
    ];
    expect(daysOf({ due_at: "2026-12-15T13:00:00Z" })).toEqual(fromToday);
    expect(daysOf({ due_at: "2026-12-31T13:00:00Z" })).toEqual(fromToday);
    expect(daysOf({})).toEqual(fromToday);
  });

  it("counts a task due later from its own day", () => {
    expect(daysOf({ due_at: "2027-01-24T11:00:00Z" })).toEqual([
      ["dayLater", "2027-01-25"],
      ["weekLater", "2027-01-31"],
    ]);
  });

  it("takes today from the task's zone just after midnight there", () => {
    const now = new Date("2026-12-31T23:30:00Z");
    expect(daysOf({}, now)[0]).toEqual(["tomorrow", "2027-01-02"]);
  });

  it("keeps the agreed wall time when the clocks change in between", () => {
    const [, week] = snoozeChoices(
      { due_at: "2027-03-26T13:00:00Z", due_has_time: true },
      BERLIN,
      NOW,
    );
    expect(week.to).toMatchObject({
      due_at: "2027-04-02T12:00:00.000Z",
      due_has_time: true,
      due_intent: { wall_clock: "2027-04-02T14:00", timezone: BERLIN },
    });
  });
});
