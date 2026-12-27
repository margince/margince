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
  dealSentence,
  dealWords,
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

it("localizes a deal assessment without changing the task title", () => {
  const row = dealRow("d", "act_now", {
    source: { kind: "task", task_title: "Send scope 1 Dec 2026" },
    sentence: {
      made_at: "2026-08-31T06:42:00Z",
      made_by: "model",
      text: "Anruf am 2 Dec 2026.",
    },
  });
  expect(dealSentence(row, (key) => key, "de")).toBe(
    "Send scope 1 Dec 2026 · Anruf am 2. Dezember 2026.",
  );
});

const ruled = (text: string) =>
  ({ text, made_by: "rule", made_at: "2026-08-31T06:42:00Z" }) as const;
const worded = (row: ReturnType<typeof dealRow>) =>
  dealWords(row, (key) => key);

it.each([
  ["an absence", { sentence: { ...ruled("Quiet."), states_absence: true } }],
  [
    "a failed send",
    {
      state: "review",
      source: { kind: "exchange", delivery_issue: "bounced" },
      sentence: ruled("Quiet."),
    },
  ],
] as const)("lets nobody speak for %s", (_, over) => {
  const row = dealRow("d", "waiting", over);
  expect(worded(row)).toEqual({ plain: "Quiet." });
  expect(dealSentence(row, (key) => key)).toBe("Quiet.");
});

it("keeps the bubble where the server marks no absence", () => {
  const row = dealRow("d", "waiting", { sentence: ruled("Quiet.") });
  expect(worded(row)).toEqual({ said: "Quiet.", step: false });
});

it("calls a task and the rules' own advice a step", () => {
  const task = dealRow("d", "act_now", {
    source: { kind: "task", task_title: "Send scope" },
    sentence: ruled("An open task is overdue."),
  });
  expect(worded(task)).toEqual({ said: "Send scope", step: true });
  const advice = dealRow("d", "suggested", {
    source: { kind: "readiness" },
    sentence: ruled("A call is suggested."),
  });
  expect(worded(advice).step).toBe(true);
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
    companyZone: browserZone(),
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
