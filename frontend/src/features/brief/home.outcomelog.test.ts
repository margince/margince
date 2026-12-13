/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { afterEach, describe, expect, it } from "vitest";
import {
  forgetOutcome,
  type LoggedOutcome,
  loggedToday,
  rememberOutcome,
} from "./home.outcomelog";

afterEach(() => window.localStorage.clear());

describe("the day's outcomes", () => {
  const entry = (call: string, at: string): LoggedOutcome => ({
    call_id: call,
    deal_id: "a",
    deal_name: "Deal a",
    outcome: "no_answer",
    at,
  });
  const noon = Date.parse("2026-12-14T12:00:00Z");

  it("lists today's newest first and drops yesterday's and another seat's", () => {
    rememberOutcome("s1", "UTC", entry("old", "2026-12-13T12:00:00Z"));
    rememberOutcome("s1", "UTC", entry("one", "2026-12-14T09:00:00Z"));
    rememberOutcome("s1", "UTC", entry("two", "2026-12-14T10:00:00Z"));
    expect(loggedToday("s1", "UTC", noon).map((e) => e.call_id)).toEqual([
      "two",
      "one",
    ]);
    expect(loggedToday("s2", "UTC", noon)).toEqual([]);
  });

  it("forgets an outcome once it is taken back", () => {
    rememberOutcome("s1", "UTC", entry("one", new Date().toISOString()));
    forgetOutcome("s1", "UTC", "one");
    expect(loggedToday("s1", "UTC", Date.now())).toEqual([]);
  });
});
