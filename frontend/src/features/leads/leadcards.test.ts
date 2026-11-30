import { describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { firstMessage } from "./leadcards";
import { timeline } from "./leadtimeline.testkit";

type Activity = components["schemas"]["Activity"];

function row(extra: Partial<Activity>): Activity {
  return {
    occurred_precision: "instant",
    offers_email: false,
    id: "a1",
    kind: "email",
    direction: "inbound",
    body: "We run 120 vans.",
    occurred_at: "2026-08-02T09:00:00Z",
    is_done: true,
    source: "capture",
    captured_by: "system",
    created_at: "2026-08-02T09:00:00Z",
    updated_at: "2026-08-02T09:00:00Z",
    ...extra,
  };
}

describe("firstMessage", () => {
  it("takes the oldest message from the lead that has words in it", () => {
    const first = firstMessage(
      timeline([
        row({ id: "later", occurred_at: "2026-08-09T09:00:00Z" }),
        row({
          id: "ours",
          direction: "outbound",
          occurred_at: "2026-08-01T09:00:00Z",
        }),
        row({
          id: "hidden",
          content_state: "withheld",
          occurred_at: "2026-08-01T08:00:00Z",
        }),
        row({ id: "first" }),
      ]),
    );
    expect(first?.id).toBe("first");
  });

  // On a cut page the oldest row in hand is not the first they sent. The
  // card would quote the wrong message as their ask.
  it("names nothing while older pages are unread", () => {
    expect(firstMessage(timeline([row({})], true))).toBeUndefined();
  });
});
