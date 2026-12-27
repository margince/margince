// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { formatMoneyWhole, formatNumber } from "../../format/format";
import type { Locale, PluralTranslator } from "../../i18n";
import {
  dealTaskInstructions,
  dealWords,
  exchangeNotes,
  heldText,
  type RowWords,
  softNotes,
  sourceFacts,
} from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { openValue } from "../../lib/openvalue";
import {
  decisionTitle,
  germanReviewDates,
  reviewCopy,
} from "../../lib/reviewcopy";
import { reviewWords } from "./daily.review";
import type { DealTasks } from "./daily.tasks";
import type { Priorities } from "./home.queue";

// Keep the region in the display name so otherwise identical opportunities stay distinct.
export function conciseDealName(name: string, shownCompany?: string): string {
  if (shownCompany && name.startsWith(`${shownCompany} · `)) {
    const subject = name.slice(shownCompany.length + 3).trim();
    if (subject) return subject;
  }
  return name.replace(/^deal\s*-\s*([A-Za-z]{2})\s*-\s*(?=\S)/i, "$1 · ");
}

export function pipelineValue(
  data: HomeDeals,
  rows: readonly HomeDealRow[],
  locale: Locale,
  plural: PluralTranslator,
): string | undefined {
  const { header, deals } = data;
  if (
    !header ||
    header.masked_amounts_left_out ||
    header.open_deals !== deals.length ||
    deals.some((row) => row.amount_masked)
  )
    return undefined;
  const amounts = rows.flatMap((row) => (row.amount ? [row.amount] : []));
  if (!amounts.length) return undefined;
  const totals: string[] = [];
  const groups = new Map<string, typeof amounts>();
  for (const a of amounts) {
    if (!a.currency) return undefined;
    const group = groups.get(a.currency) ?? [];
    group.push(a);
    groups.set(a.currency, group);
  }
  for (const group of groups.values()) {
    const sum = openValue(group, true);
    if (sum.kind !== "sum") return undefined;
    totals.push(formatMoneyWhole(sum.minor, sum.currency, locale));
  }
  const amount = totals.join(" · ");
  return amounts.length === rows.length
    ? amount
    : plural("daily.deals.total", rows.length, {
        priced: formatNumber(amounts.length, locale),
        count: formatNumber(rows.length, locale),
        amount,
      });
}

function reviewedSentence(
  row: HomeDealRow,
  words: RowWords,
  priorities: Priorities,
) {
  const sentence = dealWords(row, words.t);
  const decision = priorities.get(`deal:${row.id}`)?.decision;
  const headline = decision?.headline?.trim();
  if (
    !sentence.said ||
    row.sentence.made_by !== "model" ||
    dealTaskInstructions(row)
  )
    return sentence;
  const local = (text: string) =>
    words.locale === "de" ? germanReviewDates(text) : text;
  const said =
    row.source.kind === "request" ? local(sentence.said) : sentence.said;
  const display = headline && decisionTitle(headline, row.company?.name);
  // A task and a check can coexist. Only expand the exact published headline.
  if (
    row.pause_ends_at ||
    row.source.delivery_issue ||
    row.private_check ||
    row.assessment_pending ||
    !decision ||
    decision.priority_only ||
    !display ||
    row.sentence.text !== headline ||
    !sentence.said.endsWith(display)
  )
    return { ...sentence, said };
  const lead = sentence.said.slice(0, -display.length) + local(display);
  const why = reviewCopy(reviewWords(decision.why, headline).more, row.name);
  if (!why || sentence.said.includes(why)) return { ...sentence, said: lead };
  const separator = /[.!?]$/u.test(lead) ? " " : ". ";
  return { ...sentence, said: `${lead}${separator}${local(why)}` };
}

/** The server leaves the holder's id out when the reader holds the task. */
const holdsTask = ({ source }: HomeDealRow) =>
  !!source.task_assignee && !source.task_assignee_id;

/** What a row rests on. The reader's own name on each row says nothing new. */
export function dailySourceFacts(row: HomeDealRow, words: RowWords) {
  const { task_assignee: _, ...source } = row.source;
  return sourceFacts(holdsTask(row) ? { ...row, source } : row, words);
}

export function dealCopy(
  row: HomeDealRow,
  words: RowWords,
  priorities: Priorities,
  tasks?: DealTasks,
) {
  const related = tasks?.get(row.id);
  const sentence = reviewedSentence(row, words, priorities);
  const instructions = related?.why?.text.trim();
  const repeated =
    instructions &&
    sentence.said &&
    (row.sentence.text === instructions ||
      sentence.said.includes(instructions) ||
      (words.locale === "de" &&
        sentence.said.includes(germanReviewDates(instructions))));
  const source = [
    ...dailySourceFacts(row, words),
    ...exchangeNotes(row, words).map((note) => note.text),
  ];
  const notes = [
    ...softNotes(row, words.t).map((note) => note.text),
    heldText(row, words),
  ].filter((note): note is string => !!note);
  const lines = [source, ...[...new Set(notes)].map((note) => [note])];
  const spoken = sentence.said ?? sentence.plain;
  const details = lines.filter(
    (facts) => facts.length > 0 && facts.join(" · ") !== spoken,
  );
  // The dated source stays current when a meeting's relative date has expired.
  const speaks = sentence.said || sentence.plain || sentence.quote;
  // When the reader's own task was created waits behind Details.
  const folded = notes.length > 0 || holdsTask(row);
  return {
    related,
    said:
      instructions && !repeated
        ? { ...sentence, plain: instructions }
        : sentence,
    bare: speaks && folded ? undefined : details.shift(),
    details,
  };
}
