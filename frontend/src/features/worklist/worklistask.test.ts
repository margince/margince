// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import type { WorklistItem } from "../../lib/worklisttypes";
import { askedReason, askKey } from "./worklistask";

function briefItem(over: Partial<WorklistItem> = {}): WorklistItem {
  return {
    occurred_precision: "instant",
    id: "brief-1",
    source: "brief_item",
    category: "deals_at_risk",
    level: 2,
    consequence: "none",
    because: [],
    actions: ["act", "set_aside", "dismiss"],
    ...over,
  };
}

describe("a brief item's ask", () => {
  it("leads with the most actionable reason the server sent", () => {
    const item = briefItem({
      kind: "stalled",
      because: [{ kind: "no_next_step" }, { kind: "closing_soon" }],
    });
    expect(askKey(item)).toBe("worklist.ask.brief.closing_soon");
    expect(askedReason(item)).toBe("closing_soon");
  });

  it("keeps the stalled signal as the only generic reason", () => {
    expect(askKey(briefItem({ kind: "stalled" }))).toBe(
      "worklist.ask.brief.signal.stalled",
    );
  });

  it.each(["moved", "opportunity", "closing_soon", undefined])(
    "has no generic caption for signal %s when no reason names it",
    (kind) => {
      const item = briefItem({ kind, because: [{ kind: "quiet_days" }] });
      expect(askKey(item)).toBeNull();
      expect(askedReason(item)).toBeUndefined();
    },
  );

  it.each([
    "task",
    "conversation_claim",
    "meeting",
    "notice",
    "weekly_commitment",
    "batch",
  ] as const)("has no stock sentence for a %s row", (source) => {
    const item = briefItem({ source, because: [{ kind: "closing_soon" }] });
    expect(askKey(item)).toBeNull();
    expect(askedReason(item)).toBeUndefined();
  });

  it("keeps the exceptions a task and a meeting still ask", () => {
    expect(
      askKey(
        briefItem({
          source: "task",
          request_check: { state: "text_not_checked" },
        }),
      ),
    ).toBe("worklist.ask.task_unchecked");
    expect(
      askKey(
        Object.assign(briefItem({ source: "meeting" }), {
          email_summary: { calendar_invitation: true },
        }),
      ),
    ).toBe("worklist.ask.invitation");
  });
});
