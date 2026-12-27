import { describe, expect, it } from "vitest";
import { type Translator, translate } from "../../i18n";
import { en } from "../../i18n/en";
import { leadRow } from "../../testing/home.fixtures";
import {
  leadActionKind,
  leadMark,
  leadOpenLabel,
  leadQueueAt,
  leadSentence,
  leadSourceText,
  leadWords,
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
    expect(leadSentence(row, (key) => en[key], "en")).toBe(
      "Call about the quote",
    );
  });

  it("prefers a task's specific instructions over its classification", () => {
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
    expect(leadSentence(row, (key) => en[key], "en")).toBe(
      "Call about the quote",
    );
    expect(
      leadSentence(
        {
          ...row,
          next_attempt: {
            at: at(10),
            has_time: true,
            subject: "Call about the quote",
            instructions: "Ask whether both sites need installation.",
          },
        },
        (key) => en[key],
        "en",
      ),
    ).toBe("Ask whether both sites need installation.");
  });
});

it("says a lead with no assessment in nobody's voice", () => {
  const t = (key: keyof typeof en) => en[key];
  const row = leadRow("a", { state: "attempt_due", next_attempt: undefined });
  expect(leadWords(row, t, "en")).toEqual({
    plain: en["lead.assessment.reviewWhy"],
  });
  expect(
    leadWords({ ...row, assessment_reason: "Asked for a price." }, t, "en"),
  ).toEqual({ said: "Asked for a price." });
});

it("keeps the localized date when a seller pins a lead", () => {
  const row = leadRow("review", {
    assessment_reason: "Gọi trước 29 Dec 2026.",
    next_attempt: undefined,
  });
  expect(leadSentence(row, (key) => en[key], "vi")).toBe(
    "Gọi trước 29 thg 12, 2026.",
  );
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
  expect(leadSentence(row, (key) => en[key], "en")).toBe(row.assessment_reason);
  expect(leadQueueAt(row)).toBeUndefined();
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

it("uses the catalog for built-in origins and keeps a seller's own wording", () => {
  const row = leadRow("a", {
    state: "attempt_due",
    reply: undefined,
    source: {
      channel: "api",
      origin: "Cold outreach",
      origin_label_key: "leadOrigins.builtin.cold_outreach",
    },
  });
  const german: Translator = (key, params) => translate("de", key, params);
  expect(leadSourceText(row, german)).toBe("API · Kaltakquise");
  expect(
    leadSourceText(
      { ...row, source: { channel: "api", origin: "Own list" } },
      german,
    ),
  ).toBe("API · Own list");
  expect(leadOpenLabel(row, german)).toBe("Lead öffnen");
});

it.each([
  "Keine Nachrichten vorhanden. Lead befindet sich im Status engaged.",
  "No incoming messages yet. Lead in status engaged.",
  "Chưa có tin nhắn. Lead đang ở trạng thái engaged.",
])("keeps saved classification notes off the page: %s", (reason) => {
  const row = leadRow("a", {
    assessment_reason: reason,
    state: "reply_due",
    action: { kind: "email" },
    name: "Sam",
  });
  expect(
    leadSentence(row, (key, params) => translate("en", key, params), "en"),
  ).toBe("Reply to Sam");
});

it.each([
  [
    "No messages yet, but Sam booked a pilot for Friday.",
    "No messages yet, but Sam booked a pilot for Friday.",
  ],
  ["Call Sam on 26. No messages yet.", "Call Sam on 26."],
  ["A lead in the state of Texas.", "A lead in the state of Texas."],
  [
    "No messages yet. Sam booked a pilot on Friday.",
    "Sam booked a pilot on Friday.",
  ],
  [
    "Interne Vorbereitung für das Angebot abschließen.",
    "Interne Vorbereitung für das Angebot abschließen.",
  ],
  ["Chưa có tin nhắn. Hẹn Sam vào thứ Sáu.", "Hẹn Sam vào thứ Sáu."],
])("preserves the actual request in %s", (assessment_reason, expected) => {
  expect(
    leadSentence(leadRow("a", { assessment_reason }), (key) => en[key], "en"),
  ).toBe(expected);
});
