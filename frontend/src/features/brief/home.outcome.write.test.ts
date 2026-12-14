// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import {
  homeWithDeal,
  homeWithoutDeal,
  homeWithoutLead,
} from "../../lib/homerows";
import {
  dealRow,
  homeDeals,
  leadRow,
  withLeads,
} from "../../testing/home.fixtures";
import { agreedMoment, buyerWindowOf } from "./home.outcome.write";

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

describe("homeWithoutDeal", () => {
  it("drops the deal and what it counted for", () => {
    const home = homeDeals([
      dealRow("a", "act_now", { rank: 1 }),
      dealRow("b", "act_now", { rank: 2 }),
    ]);
    const next = homeWithoutDeal(home, "a");
    expect(next.deals.map((deal) => deal.id)).toEqual(["b"]);
    expect(next.counts).toMatchObject({
      open_deals: 1,
      deals_need_you: 1,
      work_through: 1,
      by_state: { act_now: 1 },
    });
    expect(next.header.open_deals).toBe(1);
    expect(homeWithoutDeal(home, "z")).toBe(home);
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

describe("homeWithoutLead", () => {
  it("takes the lead off the rows and out of the counts", () => {
    const home = withLeads(homeDeals(), [leadRow("a"), leadRow("b")]);
    const next = homeWithoutLead(home, "a");
    expect(next.leads.rows.map((row) => row.id)).toEqual(["b"]);
    expect(next.counts).toMatchObject({ leads_need_you: 1, work_through: 1 });
  });

  it("leaves a lead the read does not hold to the next read", () => {
    const home = withLeads(homeDeals(), [leadRow("a")]);
    expect(homeWithoutLead(home, "z")).toBe(home);
  });
});
