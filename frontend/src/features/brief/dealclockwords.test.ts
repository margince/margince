// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import type { HomeDealRow } from "../../lib/homedeals";
import { dealRow } from "../../testing/home.fixtures";
import { dealClocks } from "./dealclockwords";

function row(
  due: string | null,
  timeZone: string | null,
  action: "call" | "email" = "call",
): HomeDealRow {
  return dealRow("d1", "act_now", {
    action: { kind: action, label: { verb: action } },
    due: due ? { at: due, has_time: true, owner: "buyer" } : undefined,
    contact: {
      id: "c1",
      name: "Mira Lang",
      time_zone: timeZone,
      has_phone: true,
      has_email: true,
      call: { permitted: true, verdict: "allowed", consent_recorded: true },
      email: { permitted: true, verdict: "allowed", consent_recorded: true },
      missing: [],
    },
  });
}

const words = { locale: "en" as const };

describe("dealClocks", () => {
  it("names both clocks when the buyer is six hours behind the seller", () => {
    // 11:00 in Berlin is 17:00 in Bangkok on a December day.
    const clocks = dealClocks(row("2026-12-15T10:00:00Z", "Europe/Berlin"), {
      ...words,
      zone: "Asia/Bangkok",
    });
    expect(clocks).toEqual({
      kind: "two",
      text: "11:00 Berlin / 17:00 Bangkok",
    });
  });

  it("puts the day on both sides when the dates differ", () => {
    // 20:00 in Berlin is 02:00 the next day in Bangkok.
    const clocks = dealClocks(row("2026-12-15T19:00:00Z", "Europe/Berlin"), {
      ...words,
      zone: "Asia/Bangkok",
    });
    expect(clocks.kind).toBe("two");
    if (clocks.kind === "two") {
      expect(clocks.text).toMatch(/15 Dec.* 20:00 Berlin/);
      expect(clocks.text).toMatch(/16 Dec.* 02:00 Bangkok/);
    }
  });

  it("shows one clock when both read the same", () => {
    expect(
      dealClocks(row("2026-12-15T10:00:00Z", "Europe/Berlin"), {
        ...words,
        zone: "Europe/Berlin",
      }),
    ).toEqual({ kind: "none" });
  });

  it("says so when the buyer's zone is not on file", () => {
    expect(
      dealClocks(row("2026-12-15T10:00:00Z", null), {
        ...words,
        zone: "Asia/Bangkok",
      }),
    ).toEqual({ kind: "unknown" });
  });

  it("stays quiet for a mail, a day without a time, or no due", () => {
    const zone = { ...words, zone: "Asia/Bangkok" };
    expect(
      dealClocks(row("2026-12-15T10:00:00Z", "Europe/Berlin", "email"), zone),
    ).toEqual({ kind: "none" });
    expect(dealClocks(row(null, "Europe/Berlin"), zone)).toEqual({
      kind: "none",
    });
  });
});
