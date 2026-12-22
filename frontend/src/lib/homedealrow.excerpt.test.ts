// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { browserZone } from "../format/timezone";
import { translate } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { dealRow } from "../testing/home.fixtures";
import {
  actionText,
  colleagueNotes,
  dealSaid,
  dealSentence,
} from "./homedealrow";

const quoted = dealRow("d1", "waiting", {
  source: {
    kind: "exchange",
    activity_kind: "email",
    email_excerpt: "Nächste Woche",
  },
});

it.each([
  ["de", "„Nächste Woche“"],
  ["en", "“Nächste Woche”"],
  ["vi", "“Nächste Woche”"],
] as const)(
  "quotes the buyer's words as %s writes quotations",
  (locale, want) => {
    const t = (key: MessageKey, params?: Record<string, string>) =>
      translate(locale, key, params);
    expect(dealSentence(quoted, t)).toBe(want);
  },
);

it("keeps a task title and the reason for acting on it", () => {
  const row = dealRow("d", "act_now", {
    source: { kind: "task", task_title: "Send scope" },
    sentence: {
      made_at: "2026-08-31T06:42:00Z",
      made_by: "model",
      text: "The buyer meets the board at noon.",
    },
  });
  expect(dealSentence(row, (key) => key)).toBe(
    "Send scope · The buyer meets the board at noon.",
  );
});

const model = (text: string) =>
  ({ made_at: "2026-08-31T06:42:00Z", made_by: "model", text }) as const;
const key = (name: MessageKey) => name;

it("gives a rule's sentence, a buyer's quote and a task's title no voice", () => {
  expect(dealSaid(dealRow("d", "act_now"), key)?.voice).toBe(false);
  expect(dealSaid(quoted, key)?.voice).toBe(false);
  const task = dealRow("d", "act_now", {
    source: { kind: "task", task_title: "Send scope" },
  });
  expect(dealSaid(task, key)).toEqual({ text: "Send scope", voice: false });
});

it("keeps a model's sentence in the voice over a buyer's quote, and a task's title out of it", () => {
  const sentence = model("The buyer meets the board at noon.");
  expect(dealSaid({ ...quoted, sentence }, key)).toEqual({
    text: sentence.text,
    voice: true,
  });
  const task = dealRow("d", "act_now", {
    source: { kind: "task", task_title: "Send scope" },
    sentence,
  });
  expect(dealSaid(task, key)).toEqual({
    text: sentence.text,
    voice: true,
    before: "Send scope",
  });
});

it("uses a colleague's known name only for the same ID", () => {
  const at = "2026-08-31T06:42:00Z";
  const row = dealRow("d", "review", {
    reader_role: "account_owner",
    colleague: {
      answering: { id: "one", name: "sam@example.org" },
      last_contact: {
        at,
        kind: "email",
        by: { id: "one", name: "Sam Example" },
      },
      holder: { at, by: { id: "two", name: "jo@example.org" } },
    },
  });
  const lines = colleagueNotes(row, {
    t: (k, p) => translate("en", k, p),
    locale: "en",
    zone: browserZone(),
    now: Date.parse(at),
  });
  expect(lines[0]?.text).toContain("Sam Example");
  expect(lines[1]?.text).toContain("Sam Example");
  expect(lines[2]?.text).not.toContain("Sam Example");
  expect(lines.map((line) => line.text).join(" ")).not.toContain("@");
});

it("never substitutes the deal contact for a different email target", () => {
  const channel = {
    permitted: true,
    verdict: "allowed",
    consent_recorded: true,
  } as const;
  const row = dealRow("d", "act_now", {
    action: {
      kind: "email",
      label: { verb: "Write", object: "jo@example.org" },
    },
    contact: {
      id: "sam",
      name: "Sam Example",
      has_email: true,
      has_phone: true,
      call: channel,
      email: channel,
      missing: [],
    },
  });
  const t = (key: MessageKey, params?: Record<string, string>) =>
    translate("en", key, params);
  expect(actionText(row, t)).toBe(t("home.action.emailNobody"));
  expect(
    actionText(
      { ...row, action: { kind: "email", label: { verb: "Write" } } },
      t,
    ),
  ).toBe(t("home.action.email", { name: "Sam" }));
});
