// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { moveWords } from "./dealmovestep";

describe("the words of a deal's move", () => {
  it("suggests the closing ask of a meeting, with its reason behind", () => {
    expect(
      moveWords(
        "The last exchange was 19 days ago. Book a meeting with Dana, the champion.",
        "meeting_request",
        "deterministic",
      ),
    ).toEqual({
      title: "Book a meeting with Dana, the champion.",
      why: "The last exchange was 19 days ago.",
      says: "suggestion",
    });
  });

  it("states a review Margince set, and keeps when it is due on the card", () => {
    expect(
      moveWords(
        "Margince set a review of this deal. It is due in 3 days. Open it to finish it.",
        "open_review",
        "deterministic",
      ),
    ).toEqual({
      title: "Margince set a review of this deal.",
      sub: "It is due in 3 days. Open it to finish it.",
      says: "fact",
    });
  });

  it("keeps a task's own subject whole, whatever stops it holds", () => {
    const reason = "Complete the existing task: Send terms. Then call Dana";
    expect(moveWords(reason, "open_task", "deterministic").title).toBe(reason);
  });

  it("keeps a model's reason whole, so all of it stands in its bubble", () => {
    const reason = "The call promised the terms. Send them before Friday.";
    expect(moveWords(reason, "meeting_request", "model")).toEqual({
      title: reason,
      says: "suggestion",
    });
  });

  it("keeps a reason whole when nothing says who wrote it", () => {
    const reason = "The last exchange was 19 days ago. Book a meeting.";
    expect(moveWords(reason, "meeting_request", undefined).title).toBe(reason);
  });

  it("keeps the typed subject whole on a reminder to review a thread", () => {
    const reason =
      "Review whether this thread needs a follow-up: Offer v2. Signed copy";
    expect(moveWords(reason, "request_reminder", "deterministic")).toEqual({
      title: reason,
      says: "fact",
    });
  });

  it.each([undefined, "a_newer_rule"])(
    "claims no more than a fact for the rule %s",
    (rule) => {
      expect(moveWords("This deal is won.", rule, "deterministic")).toEqual({
        title: "This deal is won.",
        says: "fact",
      });
    },
  );
});
