// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { FIXTURE_TIMEZONE } from "../../testing/mefixture";
import { companySignal } from "./companysignal";

const ZONE = FIXTURE_TIMEZONE;
// Noon on 11 Dec 2026 in the record's zone, whatever the machine's clock.
const NOW = Date.parse("2026-12-11T11:00:00Z");
const SIXTY_FOUR_DAYS_AGO = "2026-10-08T11:00:00Z";

describe("a company row's signal", () => {
  it("is the touch age while the server's ladder calls the account warm", () => {
    for (const dormancy of ["active", "cooling"] as const) {
      expect(
        companySignal(
          { last_activity_at: SIXTY_FOUR_DAYS_AGO, dormancy },
          NOW,
          ZONE,
        ),
      ).toEqual({ kind: "touched", age: { unit: "day", count: 64 } });
    }
  });

  it("is quiet, counted in days, on the dormant and stale rungs", () => {
    for (const dormancy of ["dormant", "stale"] as const) {
      expect(
        companySignal(
          { last_activity_at: SIXTY_FOUR_DAYS_AGO, dormancy },
          NOW,
          ZONE,
        ),
      ).toEqual({ kind: "quiet", days: 64 });
    }
  });

  it("says nobody touched a stale account with no activity", () => {
    expect(
      companySignal({ last_activity_at: null, dormancy: "stale" }, NOW, ZONE),
    ).toEqual({ kind: "neverTouched" });
  });

  it("is nothing for a new account, and the touch age when no rung was sent", () => {
    expect(
      companySignal({ last_activity_at: null, dormancy: "new" }, NOW, ZONE),
    ).toBeNull();
    expect(
      companySignal({ last_activity_at: SIXTY_FOUR_DAYS_AGO }, NOW, ZONE),
    ).toEqual({ kind: "touched", age: { unit: "day", count: 64 } });
  });
});
