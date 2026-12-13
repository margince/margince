import { describe, expect, it } from "vitest";
import { en } from "../../i18n/en";
import { leadRow } from "../../testing/home.fixtures";
import { leadSentence, replyTimerText } from "./homeleadrow";

const plural = (
  base: string,
  count: number,
  params?: Record<string, string>,
) => {
  const key = `${base}_${count === 1 ? "one" : "other"}` as keyof typeof en;
  return en[key].replace("{count}", params?.count ?? String(count));
};

const NOW = Date.parse("2026-08-31T08:00:00Z");
const at = (minutes: number) => new Date(NOW + minutes * 60_000).toISOString();
const reply = (minutes: number) => ({
  sla_deadline_at: at(minutes),
  state: "within_target" as const,
});

describe("the reply timer", () => {
  it("reads minute 61 of a 60 minute deadline as overdue by 1 min", () => {
    expect(replyTimerText(reply(-1), NOW, plural as never)).toBe(
      "overdue by 1 min",
    );
  });

  it("counts the time left in minutes, then hours, then days", () => {
    expect(replyTimerText(reply(5), NOW, plural as never)).toBe("5 min left");
    expect(replyTimerText(reply(150), NOW, plural as never)).toBe("2 h left");
    expect(replyTimerText(reply(3 * 24 * 60), NOW, plural as never)).toBe(
      "3 days left",
    );
  });

  it("never reads zero minutes", () => {
    expect(
      replyTimerText(
        { ...reply(0), sla_deadline_at: new Date(NOW + 20_000).toISOString() },
        NOW,
        plural as never,
      ),
    ).toBe("1 min left");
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
