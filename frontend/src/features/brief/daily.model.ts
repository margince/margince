// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { formatNumber } from "../../format/format";
import { firstWordOfName } from "../../format/nametitle";
import type { Locale, PluralTranslator, Translator } from "../../i18n";
import { looksLikeEmail } from "../../lib/emailshape";
import { actionText, dealSentence } from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { subjectByMargince } from "../../lib/systemdisplay";
import { isUuid } from "../../lib/uuid";
import { itemTitle } from "../../lib/worklistcopy";
import { everySourceAnswered } from "./home.model";
import {
  activeDecisions,
  currentRows,
  dealDeferred,
  housekeeping,
  namesEntry,
  type QueueEntry,
} from "./home.queue";
import { type HomeLeadRow, leadActionKind, leadSentence } from "./homeleadrow";

/** How many keys a Focus round begins with. */
export const ROUND_ROWS = 5;

const OBLIGATION_KINDS = ["deal", "lead", "mail", "sent", "activity"] as const;
type ObligationKind = (typeof OBLIGATION_KINDS)[number];

type Review = NonNullable<HomeDeals["review"]>;
type WorklistItem = HomeDeals["other_work"][number];

/**
 * One published recommendation the reader may act on: its obligation, its
 * words, and where it leads. `entry` is the Worklist row that holds the same
 * obligation; without one, the record, message or task it names is the way in.
 */
export type Recommendation = Readonly<{
  obligation: string;
  kind: ObligationKind;
  id: string;
  action: "act" | "check";
  /** The review's short opening line, or its whole reason when it has none. */
  title: string;
  /** The reason after the opening line; empty when the title is the reason. */
  more: string;
  entry?: QueueEntry;
  deal?: HomeDealRow;
  lead?: HomeLeadRow;
  item?: WorklistItem;
  suggestDeal: boolean;
}>;

/**
 * What the review says about today. `reviewed` carries the first
 * recommendation only while it holds, and every other one after it in the
 * server's order. `previous` dates a review being redone; `stale` marks an
 * answer a later refresh could not replace.
 */
export type DailyAdvice =
  | Readonly<{ state: "none" | "unavailable" }>
  | Readonly<{ state: "pending"; next?: QueueEntry }>
  | Readonly<{
      state: "reviewed";
      first?: Recommendation;
      /** The review's own first dropped out and `first` is the next one in its order. */
      nextAvailable: boolean;
      upNext: readonly Recommendation[];
      previous?: string;
      partial: boolean;
      stale: boolean;
    }>;

export type DailyFront = Readonly<{
  advice: DailyAdvice;
  urgent: readonly { entry: QueueEntry; item: WorklistItem }[];
  /** The keys a new Focus round begins with: recommended rows, then the queue's order. */
  round: readonly string[];
}>;

const kindOf = (value: string): ObligationKind | undefined =>
  OBLIGATION_KINDS.find((kind) => kind === value);

/** The record, message or task an obligation names, found in the Home read. */
function targetOf(
  data: HomeDeals,
  queue: readonly QueueEntry[],
  kind: ObligationKind,
  id: string,
  obligation: string,
) {
  const entry = queue.find((candidate) => namesEntry(candidate, obligation));
  const item = data.other_work.find(
    (row) =>
      row.id === id &&
      ((kind === "sent" && row.source === "awaiting_reply") ||
        (kind === "mail" && row.source === "customer_waiting") ||
        (kind === "activity" && row.source === "task")),
  );
  const deal = data.deals.find(
    (row) =>
      !dealDeferred(row) &&
      (kind === "activity" ? row.action?.task_id === id : row.id === id),
  );
  const lead = data.leads.rows.find((row) => row.id === id);
  if (kind === "deal" || kind === "activity")
    return deal || item || entry ? { entry, deal, item } : undefined;
  if (kind === "lead") return lead ? { entry, lead } : undefined;
  return item || entry ? { entry, item } : undefined;
}

// Older servers do not verify targets outside the visible rows.

export function recommendations(
  data: HomeDeals,
  review: Review,
  queue: readonly QueueEntry[],
): Recommendation[] {
  const seen = new Set<string>();
  const current = { ...data, other_work: currentRows(data.other_work) };
  return activeDecisions(review).flatMap((decision) => {
    const { obligation, action } = decision;
    const why = decision.why.trim();
    if ((action !== "act" && action !== "check") || !why) return [];
    const named = seen.has(obligation)
      ? undefined
      : parseObligation(obligation);
    const target =
      named && targetOf(current, queue, named.kind, named.id, obligation);
    const verified = data.plan?.items.includes(decision);
    if (
      !named ||
      (!target && !verified) ||
      (target?.entry && seen.has(target.entry.key))
    )
      return [];
    if (target?.entry) seen.add(target.entry.key);
    seen.add(obligation);
    return [
      {
        obligation,
        ...named,
        action,
        ...wordsOf(why, decision.headline),
        // The review or the lead's own assessment may ask for the deal check.
        suggestDeal:
          decision.suggest_deal === true || target?.lead?.suggest_deal === true,
        ...target,
      },
    ];
  });
}

/** A record kind and UUID, or nothing when the obligation is not one. */
function parseObligation(obligation: string) {
  const [prefix = "", id = "", ...extra] = obligation.split(":");
  const kind = kindOf(prefix);
  return kind && extra.length === 0 && isUuid(id) ? { kind, id } : undefined;
}

/** The short headline as the title, and the reason after it as the rest. */
function wordsOf(why: string, headline: string | undefined) {
  const title = headline?.trim();
  if (!title) return { title: why, more: "" };
  // A lead explanation can end with the same next step as its headline.
  const more =
    why.startsWith(title) &&
    (!why[title.length] || /\s/.test(why.charAt(title.length)))
      ? why.slice(title.length).trim()
      : why.endsWith(` ${title}`)
        ? why.slice(0, -title.length).trim()
        : why;
  return { title, more };
}

function adviceOf(
  data: HomeDeals,
  review: Review,
  queue: readonly QueueEntry[],
  stale: boolean,
): DailyAdvice {
  if (review.coverage === "unavailable") return { state: "unavailable" };
  if (review.coverage === "pending" && !review.as_of)
    return {
      state: "pending",
      next: queue.find(
        (e) => e.kind !== "other" || e.item.urgent || !housekeeping(e.item),
      ),
    };
  const active = recommendations(data, review, queue);
  // A first that was done, paused or withdrawn gives its place to the next
  // published action, named as such until the review designates one again.
  const named = active.find((rec) => rec.obligation === review.first);
  const first = named ?? active[0];
  return {
    state: "reviewed",
    first,
    nextAvailable: !!review.first && !named && !!first,
    upNext: active.filter((rec) => rec !== first),
    previous: review.coverage === "pending" ? review.as_of : undefined,
    partial: review.coverage === "partial",
    stale,
  };
}

// The Worklist owns urgency. Keep these rows outside the saved AI result.
function urgentTasks(
  queue: readonly QueueEntry[],
  picked: Set<string | undefined>,
) {
  const tasks: { entry: QueueEntry; item: WorklistItem }[] = [];
  for (const entry of queue) {
    const item =
      entry.kind === "other"
        ? entry.item
        : entry.kind === "deal"
          ? entry.task
          : undefined;
    if (
      item?.source !== "task" ||
      !item.urgent ||
      item.batch ||
      picked.has(entry.key) ||
      picked.has(`activity:${item.id}`)
    )
      continue;
    tasks.push({ entry, item });
  }
  return tasks;
}

export function reviewSummary(
  advice: DailyAdvice,
  t: Translator,
  plural: PluralTranslator,
  locale: Locale,
) {
  if (advice.state !== "reviewed" || !advice.first) return "";
  const picks = [advice.first, ...advice.upNext];
  const actions = picks.filter((rec) => rec.action === "act").length;
  const checks = picks.length - actions;
  return [
    t("daily.review.title"),
    actions &&
      plural("daily.review.actions", actions, {
        count: formatNumber(actions, locale),
      }),
    checks &&
      plural("daily.review.checks", checks, {
        count: formatNumber(checks, locale),
      }),
  ]
    .filter(Boolean)
    .join(" · ");
}

export type NextRow = Pick<
  Recommendation,
  "kind" | "id" | "obligation" | "title" | "entry" | "deal" | "lead" | "item"
> &
  (
    | (Pick<Recommendation, "more" | "action"> & { worklist?: false })
    | { worklist: true; more?: never; action?: never }
  );

export function nextRows(
  front: DailyFront,
  t: Translator,
  locale: Locale,
): readonly NextRow[] {
  const { advice, urgent } = front;
  const ranked = advice.state === "reviewed" ? advice.upNext : [];
  return [
    ...ranked,
    ...urgent.map(
      ({ entry, item }): NextRow => ({
        obligation: `activity:${item.id}`,
        kind: "activity",
        id: item.id,
        title: itemTitle(item, t, locale, true),
        entry,
        item,
        worklist: true,
      }),
    ),
  ];
}

function displayReview(data: HomeDeals | undefined): Review | undefined {
  const plan = data?.plan;
  if (!plan) return data?.review;
  if (plan.mode === "working") return { coverage: "pending", decisions: [] };
  if (plan.mode === "quiet")
    return { coverage: "complete", decisions: [], as_of: plan.as_of };
  if (plan.mode !== "dated" && plan.mode !== "personal") return undefined;
  return {
    coverage:
      plan.mode === "dated"
        ? "pending"
        : data?.review?.coverage === "partial"
          ? "partial"
          : "complete",
    as_of: plan.as_of,
    first:
      (data?.review?.as_of === plan.as_of ? data?.review?.first : undefined) ??
      plan.items[0]?.obligation,
    decisions: plan.items,
  };
}

export function dailyFront(
  data: HomeDeals | undefined,
  queue: readonly QueueEntry[],
  /** The last refresh failed, so the answer on screen may be old. */
  stale = false,
): DailyFront {
  const review = displayReview(data);
  const advice: DailyAdvice =
    !data || !review ? { state: "none" } : adviceOf(data, review, queue, stale);
  const picked = new Set(
    advice.state === "reviewed"
      ? [advice.first, ...advice.upNext].flatMap((rec) => [
          rec?.entry?.key,
          rec?.obligation,
        ])
      : [],
  );
  if (advice.state === "pending") picked.add(advice.next?.key);
  return {
    advice,
    urgent: urgentTasks(queue, picked),
    round: queue
      .filter(
        (e) =>
          e.kind !== "other" ||
          e.item.urgent ||
          picked.has(e.key) ||
          !housekeeping(e.item),
      )
      .slice(0, ROUND_ROWS)
      .map((entry) => entry.key),
  };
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
  looksLikeEmail(name) ? name : firstWordOfName(name) || name.trim();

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
      entry.reviewAction !== "check" && (kind === "call" || kind === "email")
        ? actionText(deal, t)
        : undefined;
    return asked
      ? { text: asked, voice: true }
      : { text: deal.name, voice: false };
  }
  if (entry.kind === "lead") {
    const { lead } = entry;
    const name = firstWord(lead.name);
    const kind = leadActionKind(lead);
    if (kind === "email")
      return {
        text: t(
          lead.state === "reply_due"
            ? "home.action.replyLead"
            : "home.action.email",
          { name },
        ),
        voice: true,
      };
    if (kind === "call")
      return { text: t("home.action.call", { name }), voice: true };
    return { text: lead.name, voice: false };
  }
  // The contact goes on the meta line under it, so the step stays one clause.
  return {
    text: itemTitle(entry.item, t, locale, true),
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
    return {
      text: leadSentence(entry.lead, t),
      voice: !typed && !!entry.lead.assessment_reason?.trim(),
    };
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

/** Advice that leaves nothing to say: no review, or a whole, current one with no recommendation. */
function adviceIsQuiet(advice: DailyAdvice): boolean {
  if (advice.state === "none") return true;
  return (
    advice.state === "reviewed" &&
    !advice.first &&
    advice.upNext.length === 0 &&
    !advice.previous &&
    !advice.partial
  );
}

/**
 * A day with nothing in it. Every source answered on a fresh read and the
 * advice is quiet. The Worklist, later work, calendar, deals and leads are
 * empty, and so are recent milestones and system issues. Only then may the
 * front page say the day is clear. Finance is read apart and never holds it.
 */
export function isClearDay(
  data: HomeDeals | undefined,
  front: DailyFront,
  work: number,
  stale: boolean,
): boolean {
  if (!data || stale || work > 0 || !everySourceAnswered(data.sections))
    return false;
  const { leads, system } = data;
  return (
    adviceIsQuiet(front.advice) &&
    data.other_work.length === 0 &&
    data.sections.other_work.empty_reason !== "work_outside_today" &&
    (data.progress?.length ?? 0) === 0 &&
    system.issues.length === 0 &&
    !data.counts.system_issues &&
    system.state.state === "loaded" &&
    data.meetings.length === 0 &&
    data.deals.length === 0 &&
    leads.rows.length === 0 &&
    !leads.folded &&
    (leads.waiting?.length ?? 0) === 0 &&
    (leads.dormant_count ?? 0) === 0
  );
}

/** The quiet lead's title: why nothing is marked first, in the order that matters. */
export function quietWords(
  t: Translator,
  plural: PluralTranslator,
  locale: Locale,
  data: HomeDeals | undefined,
  front: DailyFront,
  stale: boolean,
): string {
  const { advice, urgent } = front;
  if (stale || !data || !everySourceAnswered(data.sections))
    return t("home.sentence.unread");
  if (advice.state === "pending")
    return advice.next
      ? entryHeadline(advice.next, t, locale).text
      : t("homeReview.pending");
  if (urgent.length) return t("daily.priority.openTasks");
  if (advice.state === "unavailable") return t("homeReview.unavailable");
  const unassessed = data.deals.filter((row) => row.assessment_pending).length;
  if (unassessed > 0)
    return plural("daily.priority.unassessed", unassessed, {
      count: formatNumber(unassessed, locale),
    });
  const bounced = data.deals.find((row) => row.source.delivery_issue);
  if (bounced) return t("daily.priority.undelivered", { name: bounced.name });
  return t("daily.priority.quiet");
}
