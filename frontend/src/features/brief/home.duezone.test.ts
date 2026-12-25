// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { type Translator, translate, translatePlural } from "../../i18n";
import { dueText, type RowWords } from "../../lib/homedealrow";
import { dealWorkWords } from "../../lib/workrow";
import { dealRow, leadRow } from "../../testing/home.fixtures";
import { commitmentWords } from "./home.nothingdue";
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
