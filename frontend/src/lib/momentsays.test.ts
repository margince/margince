// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import type { components } from "../api/schema";
import { momentReason, momentSays } from "./momentsays";

type Rule = components["schemas"]["ContactMomentRule"];

describe("what a moment's headline is", () => {
  it("is a suggestion only where it names something to do", () => {
    expect(momentSays({ rule: "meeting_prep" })).toBe("suggestion");
    expect(momentSays({ rule: "gone_quiet" })).toBe("fact");
  });

  it("is a fact once the card asks whether the promise is kept", () => {
    expect(
      momentSays({
        rule: "meeting_prep",
        may_be_done: {
          promise_type: "claim",
          promise_id: "c-1",
          email_activity_id: "a-1",
          wrote_at: "2026-08-10T09:00:00Z",
        },
      }),
    ).toBe("fact");
  });

  it("is a fact for a rule a newer server adds", () => {
    expect(momentSays({ rule: "a_newer_rule" as Rule })).toBe("fact");
  });
});

describe("where a moment's reason goes", () => {
  it("stays under the step for a promise, whose day the reader works to", () => {
    expect(momentReason({ rule: "open_promise" }, "Due Friday")).toEqual({
      sub: "Due Friday",
    });
  });

  it("goes behind the Breakdown for every other rung", () => {
    expect(momentReason({ rule: "gone_quiet" }, "After 7 days")).toEqual({
      why: "After 7 days",
    });
  });
});
