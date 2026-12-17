// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Locale, Translator } from "../../i18n";
import { looksLikeEmail } from "../../lib/emailshape";
import { actionText, dealSentence } from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { subjectByMargince } from "../../lib/systemdisplay";
import { itemTitle } from "../../lib/worklistcopy";
import { type QueueEntry, reviewKey } from "./home.queue";
import { leadSentence } from "./homeleadrow";

/** How many rows "Up next" lists under the lead. */
export const UP_NEXT_ROWS = 4;

/**
 * What leads the edition. `reviewed` is the published review's first
 * obligation, with its reason. `ordered` is the first row of the queue's own
 * order when no review ranks the day. `quiet` is a review that names nothing.
 */
export type DailyLead =
  | Readonly<{ kind: "reviewed"; entry: QueueEntry; why: string }>
  | Readonly<{ kind: "ordered"; entry: QueueEntry }>
  | Readonly<{ kind: "quiet" }>
  | Readonly<{ kind: "none" }>;

export type DailyFront = Readonly<{
  lead: DailyLead;
  upNext: readonly QueueEntry[];
  /** The keys the Focus tab works through: the lead, then Up next. */
  round: readonly string[];
}>;

const reviewed = (data: HomeDeals) =>
  data.review?.coverage === "complete" || data.review?.coverage === "partial";

/**
 * The front page's lead and the rows after it, from the drawer's own queue so
 * both name the same work in the same order. A review's first obligation leads
 * only while its row is still in the queue: a row that left takes its advice
 * with it. Without a review the queue's own order leads, and a review that
 * names no first obligation is a quiet day, not a reason to promote a row.
 */
export function dailyFront(
  data: HomeDeals | undefined,
  queue: readonly QueueEntry[],
): DailyFront {
  if (!data) return { lead: { kind: "none" }, upNext: [], round: [] };
  const lead = leadOf(data, queue);
  const leadKey = "entry" in lead ? lead.entry.key : undefined;
  const upNext = queue
    .filter((entry) => entry.key !== leadKey)
    .slice(0, UP_NEXT_ROWS);
  const round = [...(leadKey ? [leadKey] : []), ...upNext.map((e) => e.key)];
  return { lead, upNext, round };
}

function leadOf(data: HomeDeals, queue: readonly QueueEntry[]): DailyLead {
  const review = data.review;
  if (review && reviewed(data)) {
    const first = review.first;
    const decision = review.decisions.find((d) => d.obligation === first);
    const entry = first
      ? queue.find((candidate) => reviewKey(candidate) === first)
      : undefined;
    if (entry && decision?.why.trim())
      return { kind: "reviewed", entry, why: decision.why };
    if (!first && review.coverage === "complete") return { kind: "quiet" };
  }
  const head = queue[0];
  return head ? { kind: "ordered", entry: head } : { kind: "none" };
}

/** The reader's own deals and the deals at accounts the reader owns, each in Home's order. */
export function dealGroups(deals: readonly HomeDealRow[]) {
  const ordered = [...deals].sort((a, b) => a.rank - b.rank);
  return {
    mine: ordered.filter(
      (row) => row.reader_role === "deal_owner" || row.reader_role === "both",
    ),
    others: ordered.filter((row) => row.reader_role === "account_owner"),
  };
}

/** A line of words and whether Margince wrote them, so the page can set them in its voice. */
export type Said = Readonly<{ text: string; voice: boolean }>;

const firstWord = (name: string) =>
  looksLikeEmail(name) ? name : (name.trim().split(/\s+/)[0] ?? name);

/**
 * What an entry asks, as a headline. A call or a mail is the rule's own
 * sentence ("Write to Daniel"); a row with no such step is named by its
 * record. Other work keeps the voice of whoever wrote its title.
 */
export function entryHeadline(
  entry: QueueEntry,
  t: Translator,
  locale: Locale,
): Said {
  if (entry.kind === "deal") {
    const { deal } = entry;
    const kind = deal.action?.kind;
    const asked =
      kind === "call" || kind === "email" ? actionText(deal, t) : undefined;
    return asked
      ? { text: asked, voice: true }
      : { text: deal.name, voice: false };
  }
  if (entry.kind === "lead") {
    const { lead } = entry;
    const name = firstWord(lead.name);
    if (lead.action.kind === "email")
      return { text: t("home.action.email", { name }), voice: true };
    if (lead.action.kind === "call")
      return { text: t("home.action.call", { name }), voice: true };
    return { text: lead.name, voice: false };
  }
  return {
    text: itemTitle(entry.item, t, locale),
    voice: subjectByMargince(entry.item),
  };
}

/**
 * The sentence under a headline. A deal's is Margince's reading of it; a
 * lead's is the rule's word for its state, unless the next attempt carries a
 * subject someone typed.
 */
export function entrySentence(
  entry: QueueEntry,
  t: Translator,
): Said | undefined {
  if (entry.kind === "deal") return dealSaid(entry.deal, t);
  if (entry.kind === "lead") {
    const typed =
      entry.lead.state === "attempt_due" && !!entry.lead.next_attempt?.subject;
    return { text: leadSentence(entry.lead, t), voice: !typed };
  }
  return undefined;
}

/**
 * A deal's sentence. Margince's own reading is its voice; a task title or the
 * buyer's quoted words, which stand in for it, are not.
 */
export function dealSaid(row: HomeDealRow, t: Translator): Said | undefined {
  const text = dealSentence(row, t);
  if (!text) return undefined;
  return { text, voice: !!row.sentence.text && !row.source.email_excerpt };
}
