import { describe, expect, it } from "vitest";
import { en } from "../../i18n/en";
import { leadRow } from "../../testing/home.fixtures";
import {
  leadActionKind,
  leadMark,
  leadQueueAt,
  leadQueueTimes,
  leadSaid,
  leadSentence,
  replyTimerText,
} from "./homeleadrow";

const t = (key: keyof typeof en, params?: Record<string, unknown>) =>
  Object.entries(params ?? {}).reduce(
    (text, [name, value]) => text.replace(`{${name}}`, String(value)),
    en[key] as string,
  );

const NOW = Date.parse("2026-08-31T08:00:00Z");
const at = (minutes: number) => new Date(NOW + minutes * 60_000).toISOString();
const reply = (minutes: number) => ({
  sla_deadline_at: at(minutes),
  state: "within_target" as const,
});

describe("the reply timer", () => {
  const timer = (minutes: number) =>
    replyTimerText(reply(minutes), NOW, t as never, "en");

  it("reads minute 61 of a 60 minute deadline as overdue by 1m", () => {
    expect(timer(-1)).toBe("overdue by 1m");
  });

  it("counts the time left in minutes, then hours, then days", () => {
    expect(timer(5)).toBe("5m left");
    expect(timer(150)).toBe("2h 30m left");
    expect(timer(3 * 24 * 60)).toBe("3d 0h left");
  });

  it("never reads zero minutes", () => {
    const soon = {
      ...reply(0),
      sla_deadline_at: new Date(NOW + 20_000).toISOString(),
    };
    expect(replyTimerText(soon, NOW, t as never, "en")).toBe("1m left");
  });
});

describe("the lead sentence", () => {
  it("names the task a due attempt waits on", () => {
    const row = leadRow("a", {
      state: "attempt_due",
      next_attempt: {
        at: at(10),
        has_time: true,
        subject: "Call about the quote",
      },
    });
    expect(leadSentence(row, (key) => en[key])).toBe("Call about the quote");
    expect(leadSaid(row, (key) => en[key]).voice).toBe(false);
  });

  it("puts only the review's reason in the voice", () => {
    const reason = "Asked for a price for two sites.";
    const row = leadRow("a", {
      state: "attempt_due",
      next_attempt: {
        at: at(10),
        has_time: true,
        subject: "Call about the quote",
      },
      assessment_status: "review",
      assessment_reason: reason,
    });
    expect(leadSaid(row, (key) => en[key])).toEqual({
      text: reason,
      voice: true,
      before: "Call about the quote",
    });
    const plain = leadRow("b", { state: "reply_due" });
    expect(leadSaid(plain, (key) => en[key]).voice).toBe(false);
  });
});

describe("the lead order", () => {
  it("keeps a due attempt behind the first replies in the drawer too", () => {
    const rows = [
      leadRow("reply", {
        rank: 0,
        state: "reply_due",
        reply: { sla_deadline_at: at(30), state: "within_target" },
      }),
      leadRow("attempt", {
        rank: 1,
        state: "attempt_due",
        next_attempt: { at: at(5), has_time: true, subject: "Call" },
      }),
    ];
    const times = leadQueueTimes(rows);
    expect(Date.parse(times.get("attempt") ?? "")).toBeGreaterThanOrEqual(
      Date.parse(times.get("reply") ?? ""),
    );
  });
});

it("shows a personal review without inventing an attempt or deadline", () => {
  const row = leadRow("review", {
    state: "attempt_due",
    assessment_status: "review",
    assessment_reason: "Check who answered the request.",
    action: { kind: "open_lead" },
    reply: { sla_deadline_at: at(-5), state: "breached" },
  });
  expect(leadMark(row)).toBe("review");
  expect(leadSentence(row, (key) => en[key])).toBe(row.assessment_reason);
  expect(leadQueueTimes([row]).get(row.id)).toBeUndefined();
});

it("opens non-sales records and notices without suggesting a call or stale first reply", () => {
  for (const assessment of [
    { lead_intent: "non_sales" },
    { assessment_status: "delivery_failed" },
    { assessment_status: "automatic_reply" },
  ] as const) {
    const row = leadRow("a", {
      ...assessment,
      state: "reply_due",
      reply: reply(-5),
      action: { kind: "call" },
    });
    expect(leadActionKind(row)).toBe("open_lead");
    expect(leadMark(row)).toBe("review");
    expect(leadQueueAt(row)).toBeUndefined();
  }
});
