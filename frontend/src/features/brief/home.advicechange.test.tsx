/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import {
  adviceChanged,
  adviceChangeLine,
  useAdviceChange,
} from "../../lib/homeadvicechange";
import { dealRow } from "../../testing/home.fixtures";

const before = dealRow("a", "act_now", {
  source: {
    kind: "request",
    party: { id: "p", name: "Mira" },
    at: "2026-12-14T09:00:00Z",
    activity_kind: "email",
  },
  sentence: { text: "Send the quote." } as never,
});
const after = dealRow("a", "act_now", {
  source: {
    kind: "request",
    party: { id: "p", name: "Mira" },
    at: "2026-12-14T10:40:00Z",
    activity_kind: "email",
  },
  sentence: { text: "Mira asked for a call." } as never,
});
const t = ((key: string, vars?: Record<string, string>) =>
  `${key}${vars ? JSON.stringify(vars) : ""}`) as never;

describe("advice that follows new buyer evidence", () => {
  it("is news only when the evidence and the sentence both changed", () => {
    expect(adviceChanged(before, after)).toBe(true);
    const reworded = {
      ...before,
      sentence: { ...before.sentence, text: "Other words." },
    };
    expect(adviceChanged(before, reworded)).toBe(false);
  });
  it("says replied only when the backend says the evidence is a reply", () => {
    const reply = {
      ...after,
      source: { ...after.source, is_reply: true },
    };
    expect(adviceChangeLine(reply, t, "en", "UTC")).toContain("replied");
    expect(adviceChangeLine(reply, t, "en", "UTC")).toContain("10:40");
    expect(adviceChangeLine(after, t, "en", "UTC")).not.toContain("replied");
    expect(adviceChangeLine(after, t, "en", "UTC")).toContain("news");
  });
  it("shows from the second read of the same deal and not before", () => {
    const hook = renderHook(({ row }) => useAdviceChange(row), {
      initialProps: { row: before },
    });
    expect(hook.result.current).toBe(false);
    hook.rerender({ row: after });
    expect(hook.result.current).toBe(true);
    hook.rerender({ row: dealRow("b", "act_now", {}) });
    expect(hook.result.current).toBe(false);
  });
});
