// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { weeklyPipeline } from "../../testing/brief.fixtures";
import { busyWeek } from "../../testing/brief.weekfixtures";
import type { WeeklyReview } from "./brief.queries";
import { rankedOutcomes } from "./brief.weekly.outcomes";

type Deal = WeeklyReview["deals"][number];

function deal(
  label: string,
  outcome: Deal["outcome"],
  worth?: { minor: number; currency: string },
): Deal {
  return {
    deal_id: label,
    label,
    outcome,
    occurred_at: "2026-07-02T10:00:00Z",
    ...(worth && {
      amount_minor_at_close: worth.minor,
      currency_at_close: worth.currency,
    }),
  };
}

const eur = (minor: number) => ({ minor, currency: "EUR" });

/** The labels in the order the week's page tells them. */
function toldOrder(deals: Deal[]): string[] {
  const review = { ...busyWeek, pipeline: weeklyPipeline, deals };
  return rankedOutcomes(review).map((one) => one.label);
}

describe("the order the week's outcomes are told in", () => {
  it("leads with the largest closed deal, won or lost alike", () => {
    expect(
      toldOrder([
        deal("small win", "won", eur(100_00)),
        deal("big loss", "lost", eur(900_00)),
        deal("mid win", "won", eur(500_00)),
      ]),
    ).toEqual(["big loss", "mid win", "small win"]);
  });

  // A minor unit of one currency is no measure of another's.
  it("ranks a deal closed in another currency after the week's own", () => {
    expect(
      toldOrder([
        deal("in dollars", "won", { minor: 5_000_000_00, currency: "USD" }),
        deal("in euros", "won", eur(100_00)),
      ]),
    ).toEqual(["in euros", "in dollars"]);
  });

  it("tells stage moves after every closed deal, in the server's order", () => {
    expect(
      toldOrder([
        deal("moved first", "moved"),
        deal("unpriced win", "won"),
        deal("moved second", "moved"),
        deal("priced win", "won", eur(100_00)),
      ]),
    ).toEqual(["priced win", "unpriced win", "moved first", "moved second"]);
  });
});
