import { describe, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { toBoardDeal } from "./boarddeal";
import type { CompanyNaming } from "./companymarks";

type Deal = components["schemas"]["Deal"];

const noCompany: CompanyNaming = { marks: new Map(), unreadable: new Set() };

function deal(overrides: Partial<Deal>): Deal {
  return {
    id: "d1",
    name: "Fleet retrofit",
    pipeline_id: "pl",
    stage_id: "s1",
    status: "open",
    source: "manual",
    captured_by: "human:u1",
    version: 4,
    created_at: "2026-06-01T00:00:00Z",
    updated_at: "2026-06-01T00:00:00Z",
    ...overrides,
  } as Deal;
}

describe("toBoardDeal", () => {
  // The wire's last_email reaches the card with the instant its age is
  // measured from, or the board would date every deal's mail as "just now".
  it("carries when mail last moved, how precisely, and which way", () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-09-15T12:00:00Z"));
    const card = toBoardDeal(
      deal({
        last_email: {
          occurred_at: "2026-09-05T12:00:00Z",
          occurred_precision: "day",
          direction: "outbound",
        },
      }),
      noCompany,
    );
    vi.useRealTimers();
    expect(card.lastEmail).toEqual({
      at: "2026-09-05T12:00:00Z",
      precision: "day",
      measuredAt: Date.parse("2026-09-15T12:00:00Z"),
      direction: "outbound",
    });
  });

  it("leaves a deal nobody mailed about without a mail line", () => {
    expect(toBoardDeal(deal({}), noCompany).lastEmail).toBeNull();
  });

  it("withholds the value when only its currency is masked", () => {
    const card = toBoardDeal(
      deal({ amount_minor: 4_800_000, masked_fields: ["currency"] }),
      noCompany,
    );
    expect(card.valueWithheld).toBe(true);
  });

  it("carries an open deal's win probability", () => {
    const card = toBoardDeal(deal({ win_probability: 40 }), noCompany);
    expect(card.probabilityPct).toBe(40);
  });

  // A won or lost deal's stage fixes it at 100 or 0, which the column says.
  it("states no probability on a closed deal", () => {
    const card = toBoardDeal(
      deal({ status: "won", win_probability: 100 }),
      noCompany,
    );
    expect(card.probabilityPct).toBeNull();
  });

  // The forecast says nothing once the deal is decided; the day it closed does.
  it("dates a closed deal by the day it closed, not its forecast", () => {
    const card = toBoardDeal(
      deal({
        status: "lost",
        closed_at: "2026-11-16T10:00:00Z",
        expected_close_date: "2026-12-31",
      }),
      noCompany,
    );
    expect(card.closedAt).toBe("2026-11-16T10:00:00Z");
    expect(card.closeDate).toBeNull();
  });

  it("dates an open deal by its forecast", () => {
    const card = toBoardDeal(
      deal({ expected_close_date: "2026-12-31" }),
      noCompany,
    );
    expect(card.closeDate).toBe("2026-12-31");
    expect(card.closedAt).toBeUndefined();
  });
});
