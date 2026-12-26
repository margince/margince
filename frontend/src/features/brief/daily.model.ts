// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { shortNameOf } from "../../format/nametitle";
import type { Locale, Translator } from "../../i18n";
import { looksLikeEmail } from "../../lib/emailshape";
import {
  actionText,
  type DealWords,
  dealTaskInstructions,
  dealWords,
  sourceName,
} from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { workKey } from "../../lib/homerows";
import { reviewCopy } from "../../lib/reviewcopy";
import { isUuid } from "../../lib/uuid";
import { itemTitle } from "../../lib/worklistcopy";
import { detailWords, titleByMargince } from "../../lib/worklistvoice";
import { reviewWords } from "./daily.review";
import { everySourceAnswered } from "./home.model";
import {
  type ActiveDecision,
  buildQueue,
  currentRows,
  dealDeferred,
  homePriorities,
  housekeeping,
  type Priorities,
  planMode,
  type QueueEntry,
  queueKeys,
} from "./home.queue";
import { type HomeLeadRow, leadContactStep, leadWords } from "./homeleadrow";

/** How many keys a Focus round begins with. */
export const ROUND_ROWS = 5;

const OBLIGATION_KINDS = ["deal", "lead", "mail", "sent", "activity"] as const;
type ObligationKind = (typeof OBLIGATION_KINDS)[number];

type WorklistItem = HomeDeals["other_work"][number];

type Target = {
  entry?: QueueEntry;
  deal?: HomeDealRow;
  lead?: HomeLeadRow;
  item?: WorklistItem;
};

/**
 * One published recommendation the reader may act on: its obligation, its
 * words, and where it leads. `entry` is the Worklist row that holds the same
 * obligation; without one, the record, message or task it names is the way in.
 */
export type Recommendation = Readonly<
  Target & {
    obligation: string;
    kind: ObligationKind;
    id: string;
    action: "act" | "check";
    priorityOnly?: boolean;
    live?: boolean;
    /** The review's short opening line, or its whole reason when it has none. */
    title: string;
    /** The reason after the opening line; empty when the title is the reason. */
    more: string;
    /** The reason is a step of its own, not a reading. */
    step?: boolean;
    /** An absence or a fault, which stands where the reason would. */
    plain?: string;
    /** The buyer's own words, which stand beside the reason and never in it. */
    quote?: string;
    /** The title is a record's own name or a typed subject, which is no step to say. */
    named?: boolean;
    suggestDeal: boolean;
  }
>;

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
  priorities: Priorities;
  queue: readonly QueueEntry[];
  advice: DailyAdvice;
  urgent: readonly { entry: QueueEntry; item: WorklistItem }[];
  /** The keys a new Focus round begins with: recommended rows, then the queue's order. */
  round: readonly string[];
}>;

const kindOf = (value: string): ObligationKind | undefined =>
  OBLIGATION_KINDS.find((kind) => kind === value);

// Several rows can name one task. Keep the first match in display order.
function reviewTargets(data: HomeDeals, queue: readonly QueueEntry[]) {
  const targets = new Map<string, Target>();
  function target(key: string): Target {
    const existing = targets.get(key);
    if (existing) return existing;
    const row: Target = {};
    targets.set(key, row);
    return row;
  }
  for (const lead of data.leads.rows) target(`lead:${lead.id}`).lead ??= lead;
  for (const entry of queue) {
    if (entry.kind === "lead" && !targets.has(entry.key)) continue;
    for (const key of queueKeys(entry)) target(key).entry ??= entry;
  }
  for (const item of currentRows(data.other_work)) {
    const key = workKey(item);
    if (key) target(key).item ??= item;
  }
  for (const deal of data.deals) {
    if (dealDeferred(deal)) continue;
    target(`deal:${deal.id}`).deal ??= deal;
    if (deal.action?.task_id)
      target(`activity:${deal.action.task_id}`).deal ??= deal;
  }
  return targets;
}

// Older servers verify only targets that appear in the visible rows.
function recommendation(
  target: Target | undefined,
  obligation: string,
  decision: ActiveDecision | undefined,
): Recommendation | undefined {
  const named = parseObligation(obligation);
  if (!named) return;
  const common = { ...named, ...target, obligation };
  if (named.kind === "deal" && target?.entry?.kind === "deal")
    common.deal = target.entry.deal;
  if (!decision) {
    if (!target?.item && !target?.entry) return;
    return {
      ...common,
      action: "act",
      live: true,
      priorityOnly: true,
      title: target.item?.title ?? "",
      more: "",
      suggestDeal: false,
    };
  }
  return {
    ...common,
    action: decision.action,
    ...reviewWords(decision.why.trim(), decision.headline),
    priorityOnly: decision.priority_only,
    suggestDeal:
      decision.suggest_deal === true || target?.lead?.suggest_deal === true,
  };
}

export function recommendations(
  data: HomeDeals,
  queue: readonly QueueEntry[],
  priorities = homePriorities(data),
): Recommendation[] {
  if (!priorities.size) return [];
  const targets = reviewTargets(data, queue);
  const rows = new Map<string, Recommendation>();
  for (const [obligation, { decision }] of priorities) {
    const target = targets.get(obligation);
    if (!target && !data.plan) continue;
    const row = recommendation(target, obligation, decision);
    if (!row) continue;
    // The first alias sets the position. Keep the first supported explanation there.
    const key = row.entry?.key ?? obligation;
    const prior = rows.get(key);
    if (
      !prior ||
      (prior.live && decision) ||
      (prior.priorityOnly && decision && !decision.priority_only)
    )
      rows.set(key, row);
  }
  return [...rows.values()];
}

/** A record kind and UUID, or nothing when the obligation is not one. */
function parseObligation(obligation: string) {
  const [prefix = "", id = "", ...extra] = obligation.split(":");
  const kind = kindOf(prefix);
  return kind && extra.length === 0 && isUuid(id) ? { kind, id } : undefined;
}

function adviceOf(
  data: HomeDeals,
  active: Recommendation[],
  stale: boolean,
  next?: QueueEntry,
): DailyAdvice {
  const mode = planMode(data);
  if (!mode) return { state: "none" };
  if (mode === "unavailable") return { state: "unavailable" };
  if (!active.length && mode === "working") return { state: "pending", next };
  const { review, plan } = data;
  const publishedFirst = plan?.items[0]?.obligation ?? review?.first;
  const first = active[0];
  return {
    state: "reviewed",
    first,
    nextAvailable:
      !data.priority_order &&
      !!publishedFirst &&
      !!first &&
      publishedFirst !== first.obligation,
    upNext: active.slice(1),
    previous: mode === "dated" ? (plan?.as_of ?? review?.as_of) : undefined,
    partial: mode === "personal" && review?.coverage === "partial",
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

export type NextRow = Pick<
  Recommendation,
  "kind" | "id" | "obligation" | "title" | "entry" | "deal" | "lead" | "item"
> &
  (
    | (Pick<Recommendation, "more" | "plain" | "quote" | "named" | "action"> & {
        worklist?: false;
      })
    | {
        worklist: true;
        more?: never;
        plain?: never;
        quote?: never;
        named?: never;
        action?: never;
      }
  );

function taskWords(rec: Recommendation) {
  // A check may concern a colleague on the same deal.
  if (rec.action !== "act" && !rec.priorityOnly) return;
  if (rec.item?.source === "task" && rec.item.why?.text.trim())
    return rec.item.why.text.trim();
  if (rec.lead?.state === "attempt_due" && rec.lead.next_attempt?.subject)
    return rec.lead.next_attempt?.instructions?.trim();
  if (rec.deal && rec.kind === "activity")
    return dealTaskInstructions(rec.deal);
}

// A saved order can outlive the text. Describe it from the current permitted row.
export function priorityWords(
  rec: Recommendation,
  t: Translator,
  locale: Locale,
): Recommendation {
  const instructions = taskWords(rec);
  if (instructions)
    return { ...rec, title: instructions, more: "", named: true, step: true };
  const name = rec.lead?.name ?? rec.deal?.name;
  const title = reviewCopy(rec.title, name);
  if (!rec.priorityOnly) {
    if (!title) {
      const reason = reviewCopy(rec.more, name);
      return reason
        ? { ...rec, title: reason, more: "" }
        : currentWords(rec, t, locale);
    }
    const more = reviewCopy(rec.more, name) ?? "";
    return title === rec.title && more === rec.more
      ? rec
      : { ...rec, title, more };
  }
  return currentWords(rec, t, locale);
}

function currentWords(
  rec: Recommendation,
  t: Translator,
  locale: Locale,
): Recommendation {
  const { item } = rec;
  const name = item ? undefined : (rec.lead?.name ?? rec.deal?.name);
  const sender =
    rec.deal?.source.kind === "request" &&
    rec.action !== "check" &&
    sourceName(rec.deal);
  const title = item
    ? itemTitle(item, t, locale, true)
    : sender
      ? t("homeReview.messageFrom", { name: sender })
      : (name ?? reviewCopy(rec.title) ?? t("daily.review.title"));
  const { said, step, plain, quote }: DealWords = item?.detail
    ? detailWords(item, item.detail, t)
    : recordWords(rec, t);
  return {
    ...rec,
    title,
    named: item
      ? !titleByMargince(item, title)
      : !sender && (name !== undefined || !!rec.priorityOnly),
    more: said && said !== title ? said : "",
    step,
    plain,
    quote,
  };
}

/** What a lead or a deal says on Home: Margince's words, and the buyer's own beside them. */
export function recordWords(
  { deal, lead }: Readonly<{ deal?: HomeDealRow; lead?: HomeLeadRow }>,
  t: Translator,
): DealWords {
  if (lead) return leadWords(lead, t);
  return deal ? dealWords(deal, t) : {};
}

export function nextRows(
  front: DailyFront,
  t: Translator,
  locale: Locale,
): readonly NextRow[] {
  const { advice, urgent } = front;
  const ranked = advice.state === "reviewed" ? advice.upNext : [];
  return [
    ...ranked.map((rec) => priorityWords(rec, t, locale)),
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

export function dailyFront(
  data: HomeDeals | undefined,
  /** The last refresh failed, so the answer on screen may be old. */
  stale = false,
): DailyFront {
  const priorities = homePriorities(data);
  const queue = buildQueue(data, priorities);
  const active = data ? recommendations(data, queue, priorities) : [];
  const picked = new Set(
    active.flatMap((rec) => [rec.entry?.key, rec.obligation]),
  );
  const round = queue
    .filter(
      (e) =>
        e.kind !== "other" ||
        e.item.urgent ||
        picked.has(e.key) ||
        !housekeeping(e.item),
    )
    .slice(0, ROUND_ROWS);
  const advice: DailyAdvice = data
    ? adviceOf(data, active, stale, round[0])
    : { state: "none" };
  if (advice.state === "pending") picked.add(advice.next?.key);
  return {
    queue,
    priorities,
    advice,
    urgent: data?.priority_order ? [] : urgentTasks(queue, picked),
    round: round.map((entry) => entry.key),
  };
}

export const writtenAs = (name: string) =>
  looksLikeEmail(name) ? name : shortNameOf(name) || name.trim();

/** A row's headline. `named` is a record's own name or a typed subject, which is no step to say. */
export type Headline = Readonly<{ text: string; named?: boolean }>;

/**
 * What an entry asks, as a headline. A call or a mail is catalog text ("Write
 * to Daniel"); a row with no such step is named by its record or its subject.
 */
export function entryHeadline(
  entry: QueueEntry,
  t: Translator,
  locale: Locale,
): Headline {
  if (entry.kind === "deal") {
    const { deal } = entry;
    const kind = deal.action?.kind;
    const asked =
      entry.reviewAction !== "check" && (kind === "call" || kind === "email")
        ? actionText(deal, t)
        : undefined;
    return asked ? { text: asked } : { text: deal.name, named: true };
  }
  if (entry.kind === "lead") {
    const { lead } = entry;
    const step = leadContactStep(lead, writtenAs(lead.name), t);
    if (step) return { text: step };
    return { text: lead.name, named: true };
  }
  return itemHeadline(entry.item, t, locale);
}

// The contact goes on the meta line under it, so the step stays one clause.
function itemHeadline(
  item: WorklistItem,
  t: Translator,
  locale: Locale,
): Headline {
  const text = itemTitle(item, t, locale, true);
  return titleByMargince(item, text) ? { text } : { text, named: true };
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

// Finance is read separately and never holds back a clear day.
export function isClearDay(
  data: HomeDeals | undefined,
  front: DailyFront,
  stale: boolean,
): boolean {
  if (
    !data ||
    stale ||
    front.queue.length > 0 ||
    !everySourceAnswered(data.sections)
  )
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
