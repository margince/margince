// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { FIXTURE_TIMEZONE } from "../testing/mefixture";
import { lastActivityMoment, spanAge, touchSignal } from "./rowsignal";

const ZONE = FIXTURE_TIMEZONE;
// Noon on 11 Dec 2026 in the record's zone, whatever the machine's clock.
const NOW = Date.parse("2026-12-11T11:00:00Z");
const quietPast14 = (days: number) => days > 14;

describe("a row's touch signal", () => {
  it("is nothing when nothing has touched the record", () => {
    expect(touchSignal(null, NOW, ZONE, quietPast14)).toBeNull();
  });

  it("counts hours for a touch earlier today", () => {
    const at = { at: "2026-12-11T08:00:00Z", precision: "instant" } as const;
    expect(touchSignal(at, NOW, ZONE, quietPast14)).toEqual({
      kind: "touched",
      age: { unit: "hour", count: 3 },
    });
  });

  it("counts no whole unit for a touch inside the hour or dated today", () => {
    const minutes = {
      at: "2026-12-11T10:40:00Z",
      precision: "instant",
    } as const;
    expect(touchSignal(minutes, NOW, ZONE)).toEqual({
      kind: "touched",
      age: { unit: "hour", count: 0 },
    });
    const dated = { at: "2026-12-11T12:00:00Z", precision: "day" } as const;
    expect(touchSignal(dated, NOW, ZONE)).toEqual({
      kind: "touched",
      age: { unit: "day", count: 0 },
    });
  });

  it("stays a touch on the last day of the quiet span", () => {
    const at = { at: "2026-11-27T11:00:00Z", precision: "instant" } as const;
    expect(touchSignal(at, NOW, ZONE, quietPast14)).toEqual({
      kind: "touched",
      age: { unit: "day", count: 14 },
    });
  });

  it("turns quiet the day the silence outlasts the span", () => {
    const at = { at: "2026-11-26T11:00:00Z", precision: "instant" } as const;
    expect(touchSignal(at, NOW, ZONE, quietPast14)).toEqual({
      kind: "quiet",
      days: 15,
    });
  });

  it("never turns quiet for a list that sets no span", () => {
    const at = { at: "2025-12-11T11:00:00Z", precision: "instant" } as const;
    expect(touchSignal(at, NOW, ZONE)).toEqual({
      kind: "touched",
      age: { unit: "day", count: 365 },
    });
  });

  it("counts a date-only touch by calendar days", () => {
    const at = { at: "2026-12-08T12:00:00Z", precision: "day" } as const;
    expect(touchSignal(at, NOW, ZONE, quietPast14)).toEqual({
      kind: "touched",
      age: { unit: "day", count: 3 },
    });
  });
});

describe("a row's last activity moment", () => {
  it("reads an instant unless the row says day", () => {
    expect(
      lastActivityMoment({ last_activity_at: "2026-12-01T09:00:00Z" }),
    ).toEqual({
      at: "2026-12-01T09:00:00Z",
      precision: "instant",
    });
    expect(
      lastActivityMoment({
        last_activity_at: "2026-12-01T12:00:00Z",
        last_activity_precision: "day",
      }),
    ).toEqual({ at: "2026-12-01T12:00:00Z", precision: "day" });
    expect(lastActivityMoment({ last_activity_at: null })).toBeNull();
  });
});

describe("a span's age", () => {
  it("is in its largest whole unit, and never below zero", () => {
    expect(spanAge(20 * 60_000)).toEqual({ unit: "minute", count: 20 });
    expect(spanAge(2.5 * 3_600_000)).toEqual({ unit: "hour", count: 2 });
    expect(spanAge(30 * 3_600_000)).toEqual({ unit: "day", count: 1 });
    expect(spanAge(-5)).toEqual({ unit: "minute", count: 0 });
  });
});
