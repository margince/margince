// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { FIXTURE_TIMEZONE } from "../testing/mefixture";
import { placed } from "./standingtimeline.window";

describe("where a dated moment stands", () => {
  it("puts a day at its start in the record zone, as the callers place theirs", () => {
    const day = Date.parse("2026-08-12T22:00:00Z");
    expect(
      placed({ at: "2026-08-13", precision: "day" }, FIXTURE_TIMEZONE),
    ).toBe(day);
    expect(
      placed(
        { at: "2026-08-13T12:00:00Z", precision: "day" },
        FIXTURE_TIMEZONE,
      ),
    ).toBe(day);
  });

  it("keeps an instant at its time", () => {
    expect(
      placed(
        { at: "2026-08-13T12:00:00Z", precision: "instant" },
        FIXTURE_TIMEZONE,
      ),
    ).toBe(Date.parse("2026-08-13T12:00:00Z"));
  });
});
