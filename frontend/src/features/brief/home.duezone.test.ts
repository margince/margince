// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { type Translator, translate, translatePlural } from "../../i18n";
import { dueText, type RowWords } from "../../lib/homedealrow";
import { itemDeadline } from "../../lib/itemdeadline";
import type { WorklistItem } from "../../lib/worklisttypes";
import { dealWorkWords, itemWorkWords } from "../../lib/workrow";
import { itemDueWhen } from "../../lib/worktime";
import { dealRow, leadRow, taskRow } from "../../testing/home.fixtures";
import { comingSentence, commitmentWords } from "./home.nothingdue";
import { dealDue } from "./home.panedue";
import { foldedLeadText, leadDueText } from "./homeleadrow";

// A deadline with no time ends with the company's day. A reader abroad must read
// one date for it on Home's cards, in the drawer's list and in its pane.

const t: Translator = (key, params) => translate("en", key, params);
const words: RowWords = {
  t,
  locale: "en",
  zone: "Asia/Tokyo",
  companyZone: "Europe/Berlin",
  now: Date.parse("2026-12-12T09:00:00Z"),
};
const at = "2026-12-15T22:59:59Z";

it("reads a deal's day on the company's calendar on every face", () => {
  const deal = dealRow("d1", "scheduled", {
    due: { at, has_time: false, owner: "seller" },
  });
  const day = /15.Dec/;
  expect(dueText(deal, words)).toMatch(day);
  expect(dealDue(deal, words)?.text).toMatch(day);
  expect(dealWorkWords(deal, words).time?.text).toMatch(day);
  expect(commitmentWords({ at, deal }, words).when).toMatch(day);
});

it("reads a lead's day on the company's calendar, folded or not", () => {
  const lead = leadRow("l1", {
    state: "attempt_due",
    next_attempt: { at, has_time: false },
  });
  expect(leadDueText(lead, words)).toMatch(/15.Dec/);
  const plural = (
    key: Parameters<typeof translatePlural>[1],
    count: number,
    params?: Record<string, string>,
  ) => translatePlural("en", key, count, params);
  const folded = { count: 1, next_due_at: at, next_due_has_time: false };
  expect(foldedLeadText(folded, { ...words, plural })).toMatch(/15.Dec/);
  expect(commitmentWords({ at, folded }, words).when).toMatch(/15.Dec/);
});

it("reads an agreed time on the reader's own clock", () => {
  const deal = dealRow("d1", "scheduled", {
    due: { at, has_time: true, owner: "seller" },
  });
  expect(dueText(deal, words)).toMatch(/16.Dec/);
});

it("counts no days late in the pane of a colleague's deal, as the row does", () => {
  const passed = { at: "2026-12-09T09:00:00Z", has_time: true };
  const due = { ...passed, owner: "seller" as const };
  const own = dealDue(dealRow("d1", "act_now", { due }), words);
  expect(own).toMatchObject({ late: true });
  expect(own?.text).toMatch(/3 days late$/);
  const theirs = dealRow("d1", "act_now", { due, reader_role: "viewer" });
  const row = dealWorkWords(theirs, words).time;
  expect(row?.spoken).not.toContain("late");
  expect(dealDue(theirs, words)?.late).toBe(row?.late === true);
  expect(dealDue(theirs, words)?.text).not.toContain("late");
});

const work = (
  source: WorklistItem["source"],
  over: Partial<WorklistItem>,
): WorklistItem => ({ ...taskRow("w1", "A title"), source, ...over });
const past = { due_at: "2026-12-10T03:00:00Z", overdue: true };
const today = { due_at: "2026-12-12T03:00:00Z", overdue: true };
const nextWeek = { due_at: "2026-12-18T03:00:00Z" };

it.each([
  ["a late request", "introduction_request", past, /^2 days late, due/],
  ["a legal deadline of today", "notice_case", today, /^late since today$/],
  ["a data request next week", "dsr", nextWeek, /^due Friday 18 December$/],
  [
    "a task due today by its day",
    "task",
    { due_at: "2026-12-12T22:59:59Z", due_has_time: false },
    /^due today$/,
  ],
] as const)(
  "words %s on Home as the Worklist does",
  (_, source, over, said) => {
    const item = work(source, over);
    const listed = itemWorkWords(item, words).time;
    expect(listed?.spoken).toMatch(said);
    expect(itemDeadline(item, words)).toEqual({
      text: listed?.spoken,
      late: listed?.late === true,
    });
  },
);

it("keeps the short words of a late task by its day", () => {
  expect(itemDeadline(work("task", past), words)).toEqual({
    text: "10 Dec · 2 days late",
    late: true,
  });
});

it("gives a quiet deal no deadline, since its date is its close", () => {
  const quiet = work("deal_at_risk", { ...today, deal: { quiet_days: 9 } });
  expect(itemDeadline(quiet, words)).toBeUndefined();
});

it.each([
  ["en", "1 more, due 18 Dec", "Next: A title, 18 Dec."],
  ["de", "1 weitere, fällig am 18. Dez.", "Als Nächstes: A title, 18. Dez."],
  [
    "vi",
    "1 việc nữa, việc tiếp theo đến hạn 18 thg 12",
    "Tiếp theo: A title, 18 thg 12.",
  ],
] as const)(
  "says once in %s that later work comes due",
  (locale, foot, next) => {
    const item = work("task", { ...nextWeek, due_has_time: false });
    const local: RowWords = {
      ...words,
      locale,
      t: (key, params) => translate(locale, key, params),
    };
    const when = itemDueWhen(item, local);
    const plain = (text: string) => text.replace(/\s/g, " ");
    expect(
      plain(
        translatePlural(locale, "home.other.later", 1, { count: "1", when }),
      ),
    ).toBe(foot);
    const coming = comingSentence({ at: nextWeek.due_at, item }, local);
    expect(plain(coming)).toBe(next);
  },
);
