/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { act, renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { factsOfActivity, factsOfNext, useBriefFacts } from "./facts";

const known = new Map([["c-1", "Dana Buyer"]]);

describe("factsOfActivity", () => {
  it("names the subject and only the contacts whose names are known", () => {
    const facts = factsOfActivity(
      {
        subject: "Kick-off",
        links: [
          { entity_type: "contact", entity_id: "c-1" },
          { entity_type: "contact", entity_id: "c-unknown" },
          { entity_type: "company", entity_id: "c-1" },
        ],
      },
      known,
    );

    expect(facts).toEqual({
      subject: "Kick-off",
      participants: [{ contact_id: "c-1", full_name: "Dana Buyer" }],
    });
  });
});

describe("useBriefFacts", () => {
  const next = {
    activity_id: "a-next",
    starts_at: "2026-12-18T09:00:00Z",
    occurred_precision: "instant" as const,
    subject: "Review",
    participants: [{ contact_id: "c-1", full_name: "Dana Buyer" }],
  };

  it("answers for the booked next meeting when opened without facts", () => {
    const { result } = renderHook(() => useBriefFacts("a-next", next));

    expect(result.current.meeting).toEqual(factsOfNext(next));
  });

  it("keeps what the opener knew for that meeting only", () => {
    const { result, rerender } = renderHook(
      ({ id }) => useBriefFacts(id, next),
      { initialProps: { id: null as string | null } },
    );
    act(() => result.current.keep("a-row", { subject: "Kick-off" }));

    rerender({ id: "a-row" });
    expect(result.current.meeting).toEqual({ subject: "Kick-off" });

    rerender({ id: "a-other" });
    expect(result.current.meeting).toBeUndefined();
  });
});
