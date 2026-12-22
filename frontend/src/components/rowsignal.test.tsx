// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import type { RowSignal } from "../lib/rowsignal";
import { FIXTURE_TIMEZONE } from "../testing/mefixture";
import { RowSignalView } from "./rowsignal";

const NOW = Date.parse("2026-12-11T11:00:00Z");
const ZONE = FIXTURE_TIMEZONE;

function drawn(signal: RowSignal) {
  const { container } = render(
    <LocaleProvider initial="en">
      <RowSignalView signal={signal} now={NOW} zone={ZONE} />
    </LocaleProvider>,
  );
  return {
    text: container.textContent,
    badge: container.querySelector(".badge"),
  };
}

afterEach(cleanup);

describe("a row's signal", () => {
  it("says a recent touch in plain words, with no badge", () => {
    const touched = drawn({
      kind: "touched",
      age: { unit: "hour", count: 3 },
    });
    expect(touched.text).toBe("Touched 3 hours ago");
    expect(touched.badge).toBeNull();
  });

  it("says a touch inside the hour is just now, and one dated today is today", () => {
    expect(
      drawn({ kind: "touched", age: { unit: "hour", count: 0 } }).text,
    ).toBe(en["list.signal.touchedJustNow"]);
    expect(
      drawn({ kind: "touched", age: { unit: "day", count: 0 } }).text,
    ).toBe(en["list.signal.touchedToday"]);
  });

  it("says a touch one date back is yesterday, and an older one in days", () => {
    expect(
      drawn({ kind: "touched", age: { unit: "day", count: 1 } }).text,
    ).toBe(en["list.signal.touchedYesterday"]);
    expect(
      drawn({ kind: "touched", age: { unit: "day", count: 12 } }).text,
    ).toBe("Touched 12 days ago");
  });

  it("asks for action in a badge once a record has gone quiet", () => {
    const quiet = drawn({ kind: "quiet", days: 64 });
    expect(quiet.text).toBe("Quiet 64 days");
    expect(quiet.badge).not.toBeNull();
    const never = drawn({ kind: "neverTouched" });
    expect(never.text).toBe(en["list.signal.neverTouched"]);
    expect(never.badge).not.toBeNull();
  });

  it("badges a reply only once it is close or late", () => {
    const later = drawn({
      kind: "replyDue",
      within: { unit: "hour", count: 6 },
      soon: false,
    });
    expect(later.text).toBe("Reply due in 6 hours");
    expect(later.badge).toBeNull();
    const soon = drawn({
      kind: "replyDue",
      within: { unit: "hour", count: 1 },
      soon: true,
    });
    expect(soon.badge).not.toBeNull();
    expect(
      drawn({ kind: "replyOverdue", by: { unit: "day", count: 1 } }).text,
    ).toBe("Reply overdue 1 day");
  });

  it("puts a next step's day before its subject, and a missed one behind a badge", () => {
    expect(
      drawn({
        kind: "nextStep",
        due: "2026-12-13",
        overdueDays: 0,
        subject: "Send the price sheet",
      }).text,
    ).toBe("13 Dec · Send the price sheet");
    const missed = drawn({
      kind: "nextStep",
      due: "2026-12-08",
      overdueDays: 3,
      subject: "Call back",
    });
    expect(missed.text).toBe("Overdue 3 daysCall back");
    expect(missed.badge).not.toBeNull();
  });

  it("states a stall as idle time, in the grammar of every other signal", () => {
    const stalled = drawn({ kind: "stalled", days: 24 });
    expect(stalled.text).toBe("Stalled, idle 24 days");
    expect(stalled.badge).not.toBeNull();
  });
});
