// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { type Translator, translate, translatePlural } from "../../i18n";
import { dueText, type RowWords } from "../../lib/homedealrow";
import type { WorklistItem } from "../../lib/worklisttypes";
import { dealWorkWords } from "../../lib/workrow";
import { dealRow, leadRow, taskRow } from "../../testing/home.fixtures";
import { commitmentWords } from "./home.nothingdue";
import { otherDue } from "./home.otherdue";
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
  expect(commitmentWords({ at, deal }, words, () => undefined).when).toMatch(
    day,
  );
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
  expect(commitmentWords({ at, folded }, words, () => undefined).when).toMatch(
    /15.Dec/,
  );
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
  expect(dealDue(theirs, words)).toMatchObject({ late: false });
  expect(dealDue(theirs, words)?.text).not.toContain("late");
});

it("words other work on Home as the Worklist does", () => {
  const work = (
    source: WorklistItem["source"],
    over: Partial<WorklistItem>,
  ): WorklistItem => ({ ...taskRow("w1", "A title"), source, ...over });
  const past = { due_at: "2026-12-10T03:00:00Z", overdue: true };
  expect(otherDue(work("introduction_request", past), words)).toEqual({
    text: "2 days late, due Thursday 10 December",
    late: true,
  });
  const today = { due_at: "2026-12-12T03:00:00Z", overdue: true };
  expect(otherDue(work("notice_case", today), words)).toEqual({
    text: "late since today",
    late: true,
  });
  // A quiet deal's date is its close, which is no deadline.
  expect(
    otherDue(
      work("deal_at_risk", { ...today, deal: { quiet_days: 9 } }),
      words,
    ),
  ).toBeUndefined();
});
