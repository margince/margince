/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { afterEach, describe, expect, it } from "vitest";
import { dealRow, homeDeals } from "../testing/home.fixtures";
import { agreedMoment, buyerWindowOf } from "./homeoutcome";
import {
  forgetOutcome,
  type LoggedOutcome,
  loggedToday,
  rememberOutcome,
} from "./homeoutcomelog";
import { homeWithDeal } from "./homerows";

afterEach(() => window.localStorage.clear());

describe("homeWithDeal", () => {
  it("takes the answered row, keeps its place and moves the counts", () => {
    const home = homeDeals([
      dealRow("a", "act_now", { rank: 3 }),
      dealRow("b", "act_now", { rank: 4 }),
    ]);
    const next = homeWithDeal(
      home,
      dealRow("a", "waiting", { rank: 0, counts_for_today: false }),
    );
    expect(next.deals[0]).toMatchObject({ state: "waiting", rank: 3 });
    expect(next.counts).toMatchObject({
      deals_need_you: 1,
      work_through: 1,
      by_state: { act_now: 1, waiting: 1 },
    });
  });

  it("brings a row back into the counts when an undo makes it act now again", () => {
    const home = homeDeals([
      dealRow("a", "waiting", { counts_for_today: false }),
    ]);
    const next = homeWithDeal(home, dealRow("a", "act_now"));
    expect(next.counts.deals_need_you).toBe(1);
    expect(next.counts.work_through).toBe(1);
  });

  it("leaves a deal the read does not hold to the next read", () => {
    const home = homeDeals([dealRow("a", "act_now")]);
    expect(homeWithDeal(home, dealRow("z", "waiting"))).toBe(home);
  });
});

describe("agreedMoment", () => {
  it("reads a day and a clock time in the zone", () => {
    expect(agreedMoment("2026-12-14", "14:00", "Europe/Berlin")).toEqual({
      at: "2026-12-14T13:00:00.000Z",
      at_has_time: true,
    });
  });

  it("reads a day alone as the day's end", () => {
    expect(agreedMoment("2026-12-14", "", "Europe/Berlin")).toMatchObject({
      at_has_time: false,
    });
  });

  it("refuses text that is no time and a time with no day", () => {
    expect(agreedMoment("2026-12-14", "soon", "Europe/Berlin")).toBeNull();
    expect(agreedMoment("", "14:00", "Europe/Berlin")).toBeNull();
  });
});

describe("buyerWindowOf", () => {
  it("is the time the buyer asked for, and nothing else", () => {
    const at = "2026-12-14T10:00:00Z";
    expect(buyerWindowOf({ at, has_time: true, owner: "buyer" })).toBe(at);
    expect(buyerWindowOf({ at, has_time: true, owner: "seller" })).toBe(
      undefined,
    );
    expect(buyerWindowOf({ at, has_time: false, owner: "buyer" })).toBe(
      undefined,
    );
  });
});

describe("the day's outcomes", () => {
  const entry = (call: string, at: string): LoggedOutcome => ({
    call_id: call,
    deal_id: "a",
    deal_name: "Deal a",
    outcome: "no_answer",
    at,
  });
  const noon = Date.parse("2026-12-14T12:00:00Z");

  it("lists today's newest first and drops yesterday's and another seat's", () => {
    rememberOutcome("s1", "UTC", entry("old", "2026-12-13T12:00:00Z"));
    rememberOutcome("s1", "UTC", entry("one", "2026-12-14T09:00:00Z"));
    rememberOutcome("s1", "UTC", entry("two", "2026-12-14T10:00:00Z"));
    expect(loggedToday("s1", "UTC", noon).map((e) => e.call_id)).toEqual([
      "two",
      "one",
    ]);
    expect(loggedToday("s2", "UTC", noon)).toEqual([]);
  });

  it("forgets an outcome once it is taken back", () => {
    rememberOutcome("s1", "UTC", entry("one", new Date().toISOString()));
    forgetOutcome("s1", "UTC", "one");
    expect(loggedToday("s1", "UTC", Date.now())).toEqual([]);
  });
});
