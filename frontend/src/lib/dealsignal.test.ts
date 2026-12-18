// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import {
  dealRowSignal,
  dealSignal,
  overdueSignal,
  stallSignal,
} from "./dealsignal";

const ZONE = "Europe/Berlin";
// Read at noon on 11 Dec 2026 in the record's zone, whatever the machine's clock.
const NOW = Date.parse("2026-12-11T11:00:00Z");

describe("a deal's signal", () => {
  it("is the stall when the deal is stalled, even with a missed close day", () => {
    expect(
      dealSignal(
        {
          stalled: true,
          idleSince: "2026-11-17T09:00:00Z",
          closeDate: "2026-11-17",
        },
        NOW,
        ZONE,
      ),
    ).toEqual({ kind: "stalled", days: 24 });
  });

  // 23:30 on the 10th in Berlin is half a day before noon on the 11th. It is
  // one date back, the count the server's own deal ages use.
  it("counts a stall by dates crossed in the record zone, not by elapsed days", () => {
    expect(
      dealSignal(
        { stalled: true, idleSince: "2026-12-10T22:30:00Z" },
        NOW,
        ZONE,
      ),
    ).toEqual({ kind: "stalled", days: 1 });
  });

  it("counts a stall from a date-only activity by calendar days", () => {
    expect(
      dealSignal(
        {
          stalled: true,
          idleSince: "2026-12-06T00:00:00Z",
          idleSincePrecision: "day",
        },
        NOW,
        ZONE,
      ),
    ).toEqual({ kind: "stalled", days: 5 });
  });

  it("is the missed close day of a deal that has not stalled", () => {
    expect(
      dealSignal(
        { idleSince: "2026-12-10T09:00:00Z", closeDate: "2026-12-06" },
        NOW,
        ZONE,
      ),
    ).toEqual({ kind: "overdue", days: 5 });
  });

  it("is nothing when the close day is today or ahead, so the card shows the day", () => {
    for (const closeDate of ["2026-12-11", "2026-12-17"]) {
      expect(
        dealSignal({ idleSince: "2026-12-10T09:00:00Z", closeDate }, NOW, ZONE),
      ).toBeNull();
    }
  });

  it("is nothing for a deal with no close day, or a decided one", () => {
    expect(
      dealSignal({ idleSince: "2026-12-10T09:00:00Z" }, NOW, ZONE),
    ).toBeNull();
    expect(
      dealSignal(
        { idleSince: "2026-12-10T09:00:00Z", closeDate: null },
        NOW,
        ZONE,
      ),
    ).toBeNull();
  });

  it("turns overdue at the record zone's midnight, not at UTC's", () => {
    // 23:30 UTC on the 6th is already the 7th in Berlin.
    const lateEvening = Date.parse("2026-12-06T23:30:00Z");
    expect(
      dealSignal(
        { idleSince: "2026-12-01T09:00:00Z", closeDate: "2026-12-06" },
        lateEvening,
        ZONE,
      ),
    ).toEqual({ kind: "overdue", days: 1 });
  });
});

// The table states each on its own: the stall under Last signal, the missed
// day under Expected close, so one row can show both.
describe("a deal's stall and missed close day, read apart", () => {
  const both = {
    stalled: true,
    idleSince: "2026-11-17T09:00:00Z",
    closeDate: "2026-12-06",
  };

  it("reads the stall whatever the close day", () => {
    expect(stallSignal(both, NOW, ZONE)).toEqual({ kind: "stalled", days: 24 });
    expect(stallSignal({ ...both, stalled: false }, NOW, ZONE)).toBeNull();
  });

  it("reads the missed close day of a stalled deal too", () => {
    expect(overdueSignal(both, NOW, ZONE)).toEqual({
      kind: "overdue",
      days: 5,
    });
  });
});

describe("a deal row's signal", () => {
  it("calls a deal with no activity never touched, the state other lists name", () => {
    expect(
      dealRowSignal({ idleSince: "2026-12-01T09:00:00Z" }, null, NOW, ZONE),
    ).toEqual({ kind: "neverTouched" });
  });
});
