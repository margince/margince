// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { UTC_ZONE } from "../../format/timezone";
import { dealRow, homeDeals } from "../../testing/home.fixtures";
import { dealsAtGlance, foldAlike, GLANCE_ROWS, glanceOf } from "./home.glance";
import { buildQueue } from "./home.queue";

describe("dealsAtGlance", () => {
  it("lists the deals that need the reader in the drawer's order, then the quiet ones by rank", () => {
    const soon = "2026-08-31T08:00:00Z";
    const later = "2026-08-31T15:00:00Z";
    const day = homeDeals([
      dealRow("w", "waiting", { rank: 0 }),
      dealRow("late", "act_now", {
        rank: 1,
        due: { at: later, has_time: true, owner: "seller" },
      }),
      dealRow("soon", "review", {
        rank: 2,
        due: { at: soon, has_time: true, owner: "seller" },
      }),
      dealRow("mute", "act_now", { rank: 3, counts_for_today: false }),
      dealRow("h", "scheduled", { rank: 4 }),
    ]);
    const { needYou, quiet } = dealsAtGlance(day, 0, "en", UTC_ZONE);
    const drawer = buildQueue(day, 0, "en", UTC_ZONE).flatMap((entry) =>
      entry.kind === "deal" ? [entry.deal.id] : [],
    );
    expect(needYou.map((deal) => deal.id)).toEqual([...drawer, "mute"]);
    expect(drawer).toEqual(["soon", "late"]);
    expect(quiet.map((deal) => deal.id)).toEqual(["w", "h"]);
  });
});

describe("foldAlike", () => {
  const rows = ["a", "x", "a", "b", "a", "b"];

  it("says three or more alike rows once, at the place of the first", () => {
    expect(foldAlike(rows, (row) => row)).toEqual([
      { kind: "fold", key: "a", rows: ["a", "a", "a"] },
      { kind: "row", row: "x" },
      { kind: "row", row: "b" },
      { kind: "row", row: "b" },
    ]);
  });

  it("keeps the rows of a fold the reader opened", () => {
    const shown = foldAlike(rows, (row) => row, new Set(["a"]));
    expect(shown.every((entry) => entry.kind === "row")).toBe(true);
    expect(shown).toHaveLength(rows.length);
  });
});

describe("glanceOf", () => {
  const entries = foldAlike(
    ["f", "f", "f", "1", "2", "3", "4", "5", "6"],
    (row) => row,
  );

  it("shows the first entries and counts the rows behind the rest", () => {
    const glance = glanceOf(entries, false);
    expect(glance.shown).toHaveLength(GLANCE_ROWS);
    expect(glance.hiddenRows).toBe(2);
  });

  it("shows every entry once the reader asks", () => {
    expect(glanceOf(entries, true)).toEqual({
      shown: entries,
      hiddenRows: 0,
    });
  });
});
