// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { dealRow } from "../testing/home.fixtures";
import { actionText, dueText } from "./homedealrow";

const t = ((key: string, vars?: Record<string, string>) =>
  `${key}${vars ? JSON.stringify(vars) : ""}`) as never;
const words = {
  t,
  locale: "en",
  zone: "UTC",
  companyZone: "UTC",
  now: Date.parse("2026-12-14T11:01:00Z"),
} as never;

const row = (windowPassed: boolean) =>
  dealRow("a", "act_now", {
    source: { kind: "request", party: { id: "p", name: "Mira Weber" } },
    due: {
      at: "2026-12-14T11:00:00Z",
      has_time: true,
      owner: "buyer",
      window_passed: windowPassed,
    },
    contact: { id: "p", name: "Mira Weber" } as never,
    action: { kind: "email", label: { verb: "email" } },
  });

describe("a buyer window that has passed", () => {
  it("says the window ended and keeps no live deadline", () => {
    expect(dueText(row(true), words)).toContain("home.due.windowPassed");
    expect(dueText(row(true), words)).not.toContain("home.due.before");
  });
  it("offers a new time on the main action", () => {
    expect(actionText(row(true), t)).toContain("home.action.newTime");
    expect(actionText(row(false), t)).not.toContain("home.action.newTime");
  });
  it("reads as an ordinary buyer deadline while it is open", () => {
    expect(dueText(row(false), words)).toContain("home.due.buyer");
  });
});

describe("the source line", () => {
  const withSource = (source: Record<string, unknown>) =>
    dealRow("a", "act_now", {
      source: {
        kind: "request",
        party: { id: "p", name: "Mira Weber" },
        at: "2026-12-14T10:40:00Z",
        ...source,
      } as never,
    });
  it("names the mail, the call or the meeting", async () => {
    const { sourceFacts } = await import("./homedealrow");
    expect(
      sourceFacts(withSource({ activity_kind: "email" }), words)[0],
    ).toContain("home.source.mailFrom");
    expect(
      sourceFacts(withSource({ activity_kind: "call" }), words)[0],
    ).toContain("home.source.callWith");
    expect(
      sourceFacts(
        withSource({ kind: "exchange", activity_kind: "meeting" }),
        words,
      )[0],
    ).toContain("home.source.meetingWith");
    expect(sourceFacts(withSource({}), words)[0]).toContain(
      "home.source.request",
    );
  });
  it("says a buyer booked the meeting, with the time of the booking", async () => {
    const { sourceFacts } = await import("./homedealrow");
    const [text] = sourceFacts(
      withSource({
        kind: "meeting",
        activity_kind: "meeting",
        booked_at: "2026-12-14T10:52:00Z",
      }),
      words,
    );
    expect(text).toContain("home.source.bookedByBuyer");
  });
});
