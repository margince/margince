// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { translate } from "../../i18n";
import type { RowWords } from "../../lib/homedealrow";
import {
  nextDue,
  type OpenStep,
  sharedWithReader,
  taskGroupOf,
  taskRowTime,
} from "./companytask.groups";

const BERLIN = { zone: "Europe/Berlin", companyZone: "Europe/Berlin" };
// 10:00 on a Thursday in Berlin, the last day of the year.
const AS_OF = "2026-12-31T09:00:00Z";

const words = (zones = BERLIN): RowWords => ({
  t: (key, params) => translate("en", key, params),
  locale: "en",
  now: Date.parse(AS_OF),
  ...zones,
});

function step(overrides: Partial<OpenStep>): OpenStep {
  return {
    activity_id: "a-1",
    subject: "Call Dana",
    overdue: false,
    ...overrides,
  };
}

/** A task due on a day and no time, as the picker stores it for Berlin. */
const onDay = (day: string, overdue = false) =>
  step({
    due_at: `${day}T22:59:59Z`,
    due_has_time: false,
    due_intent: { wall_clock: `${day}T23:59:59`, timezone: "Europe/Berlin" },
    overdue,
  });

describe("the run a task is listed in", () => {
  it.each([
    ["2026-12-30", true, "late"],
    ["2026-12-31", false, "today"],
    ["2027-01-01", false, "this_week"],
    ["2027-01-03", false, "this_week"],
    ["2027-01-04", false, "this_week"],
    ["2027-01-07", false, "this_week"],
    ["2027-01-08", false, "later"],
  ])("puts a task due on %s in %s", (day, overdue, group) => {
    expect(taskGroupOf(onDay(day, overdue), AS_OF, BERLIN)).toBe(group);
  });

  it("keeps a task with no date apart", () => {
    expect(taskGroupOf(step({}), AS_OF, BERLIN)).toBe("none");
  });

  it("turns the day at midnight on the company's calendar, not at UTC's", () => {
    const task = onDay("2027-01-01");
    // 23:30 and 00:30 in Berlin.
    expect(taskGroupOf(task, "2026-12-31T22:30:00Z", BERLIN)).toBe("this_week");
    expect(taskGroupOf(task, "2026-12-31T23:30:00Z", BERLIN)).toBe("today");
  });

  it.each(["America/Los_Angeles", "Asia/Ho_Chi_Minh"])(
    "reads a day with no time alike for a reader in %s",
    (zone) => {
      const zones = { zone, companyZone: "Europe/Berlin" };
      expect(taskGroupOf(onDay("2026-12-31"), AS_OF, zones)).toBe("today");
      expect(taskRowTime(onDay("2027-01-03"), AS_OF, words(zones))?.text).toBe(
        "Sun 3 Jan",
      );
    },
  );

  it("counts an agreed time in the reader's own days", () => {
    const call = step({ due_at: "2026-12-31T23:30:00Z", due_has_time: true });
    expect(taskGroupOf(call, AS_OF, BERLIN)).toBe("this_week");
    expect(taskGroupOf(call, AS_OF, { ...BERLIN, zone: "UTC" })).toBe("today");
  });

  it("lists a task that may be done where its day puts it, as the Worklist does", () => {
    expect(taskGroupOf(onDay("2026-12-28"), AS_OF, BERLIN)).toBe("late");
  });
});

describe("the due text of a row", () => {
  const time = (task: OpenStep) => taskRowTime(task, AS_OF, words());

  it("counts the days a task is late, in danger", () => {
    expect(time(onDay("2026-12-15", true))).toEqual({
      text: "16 days late",
      spoken: "16 days late, due Tuesday 15 December",
      tone: "danger",
    });
  });

  it("names the hour a task was due earlier today", () => {
    const call = step({
      due_at: "2026-12-31T08:00:00Z",
      due_has_time: true,
      overdue: true,
    });
    expect(time(call)).toMatchObject({ text: "09:00", tone: "danger" });
  });

  it("gives today's hour, or Today, in warning", () => {
    const call = step({ due_at: "2026-12-31T13:00:00Z", due_has_time: true });
    expect(time(call)).toMatchObject({ text: "14:00", tone: "warning" });
    expect(time(onDay("2026-12-31"))).toMatchObject({
      text: "Today",
      tone: "warning",
    });
  });

  it("drops the weekday past the week, and the year while the day is near", () => {
    expect(time(onDay("2027-01-24"))?.text).toBe("24 Jan");
    expect(time(onDay("2028-01-24"))?.text).toBe("24 Jan 2028");
  });

  it("does not call a task late while it asks whether it is done", () => {
    const asked = time(onDay("2026-12-28"));
    expect(asked?.text).toBe("28 Dec");
    expect(asked?.tone).toBeUndefined();
    expect(time(onDay("2025-12-15"))?.text).toBe("15 Dec 2025");
  });

  it("says nothing for a task with no date", () => {
    expect(time(step({}))).toBeUndefined();
  });
});

it("finds the dated task that comes first", () => {
  const later = onDay("2027-02-01");
  const sooner = onDay("2027-01-03");
  expect(nextDue([step({}), later, sooner])).toBe(sooner);
  expect(nextDue([step({})])).toBeUndefined();
});

it("offers Mine only where the reader and a colleague both hold tasks", () => {
  const mine = step({ assignee_id: "me" });
  const theirs = step({ assignee_id: "u-2" });
  expect(sharedWithReader([mine, theirs], "me")).toBe(true);
  expect(sharedWithReader([mine, step({})], "me")).toBe(false);
  expect(sharedWithReader([theirs, step({ assignee_id: "u-3" })], "me")).toBe(
    false,
  );
  expect(sharedWithReader([mine, theirs], undefined)).toBe(false);
});
