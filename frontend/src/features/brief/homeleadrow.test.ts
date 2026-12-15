import { describe, expect, it } from "vitest";
import { en } from "../../i18n/en";
import { leadRow } from "../../testing/home.fixtures";
import {
  leadFoldKey,
  leadQueueTimes,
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
  });
});

describe("the lead fold key", () => {
  const key = (over: Parameters<typeof leadRow>[1]) =>
    leadFoldKey(leadRow("a", over), (k) => en[k]);

  it("keeps a late first reply out of a fold with one that is not", () => {
    const late = { reply: { ...reply(-5), state: "breached" as const } };
    expect(key(late)).not.toBe(key({ reply: reply(30) }));
  });

  it("keeps an unassigned lead out of a fold with a held one", () => {
    expect(key({ unassigned: true })).not.toBe(key({ unassigned: false }));
  });

  it("folds leads that read the same and carry the same flags", () => {
    expect(key({ reply: reply(30) })).toBe(key({ reply: reply(45) }));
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
