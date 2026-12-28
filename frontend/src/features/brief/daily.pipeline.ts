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
import { decisionTitle, reviewCopy, reviewDates } from "../../lib/reviewcopy";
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
  const sentence = dealWords(row, words.t, words.locale);
  const decision = priorities.get(`deal:${row.id}`)?.decision;
  const headline = decision?.headline?.trim();
  if (
    !sentence.said ||
    row.sentence.made_by !== "model" ||
    dealTaskInstructions(row)
  )
    return sentence;
  const local = (text: string) => reviewDates(text, words.locale);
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
    (sentence.said !== display && !sentence.said.endsWith(local(display)))
  )
    return sentence;
  const lead = sentence.said;
  const why = reviewCopy(reviewWords(decision.why, headline).more, row.name);
  if (!why || lead.includes(local(why))) return sentence;
  const separator = /[.!?]$/u.test(lead) ? " " : ". ";
  return { ...sentence, said: `${lead}${separator}${local(why)}` };
}

const bareWords = (text: string) =>
  ` ${text
    .normalize("NFC")
    .toLowerCase()
    .replace(/[^\p{L}\p{M}\p{N}]+/gu, " ")
    .trim()} `;

/** The cited record's own words, unless the row already shows them. */
function sourceQuote(
  row: HomeDealRow,
  { t }: RowWords,
  shown: readonly (string | null | undefined)[],
): string | undefined {
  const { excerpt, email_excerpt, delivery_issue } = row.source;
  const quote = excerpt?.trim();
  if (
    !quote ||
    email_excerpt ||
    delivery_issue ||
    row.sentence.made_by !== "rule" ||
    row.pause_ends_at ||
    row.private_check ||
    row.assessment_pending ||
    shown.some((text) => text && bareWords(text).includes(bareWords(quote)))
  )
    return undefined;
  return t("commitment.quote", { quote });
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
      sentence.said.includes(reviewDates(instructions, words.locale)));
  const source = [
    ...dailySourceFacts(row, words),
    ...exchangeNotes(row, words).map((note) => note.text),
  ];
  const notes = [
    ...softNotes(row, words.t).map((note) => note.text),
    heldText(row, words),
    row.stage_label && `${words.t("daily.lead.stage")}: ${row.stage_label}`,
  ].filter((note): note is string => !!note);
  const lines = [source, ...[...new Set(notes)].map((note) => [note])];
  const spoken = sentence.said ?? sentence.plain;
  const details = lines.filter(
    (facts) => facts.length > 0 && facts.join(" · ") !== spoken,
  );
  // The dated source stays current when a meeting's relative date has expired.
  const speaks = sentence.said || sentence.plain || sentence.quote;
  const said =
    instructions && !repeated ? { ...sentence, plain: instructions } : sentence;
  const bare = speaks ? undefined : details.shift();
  const quote = sourceQuote(row, words, [
    said.said,
    said.plain,
    instructions,
    row.name,
    ...(bare ?? []),
  ]);
  return {
    related,
    said: quote ? { ...said, quote } : said,
    quietQuote: !!quote,
    bare,
    details,
  };
}
