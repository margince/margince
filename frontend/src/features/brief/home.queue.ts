// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { readersOwn } from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { dueToday } from "../../lib/homerows";
import { viewOfCategory } from "../../lib/worklistviews";
import { isFullRow } from "./home.model";
import { rowKey } from "./home.otherdue";
import { type HomeLeadRow, leadQueueAt, leadsInHomeOrder } from "./homeleadrow";

type WorklistItem = components["schemas"]["WorklistItem"];

/** One row of the drawer's queue: a deal that needs the reader or a piece of other work. */
export type QueueEntry =
  | Readonly<{
      key: string;
      kind: "deal";
      deal: HomeDealRow;
      task?: WorklistItem;
      aliases?: readonly string[];
      separateTask?: boolean;
      reviewAction?: "act" | "check";
      /** The deadline, if the deal has one. */
      at?: string;
    }>
  | Readonly<{
      key: string;
      kind: "lead";
      lead: HomeLeadRow;
      /** The reply deadline, or the next attempt. */
      at?: string;
    }>
  | Readonly<{
      key: string;
      kind: "other";
      item: WorklistItem;
      at?: string;
    }>;

/** A decision is Other work in the category the Worklist files under Decisions, whatever its source. */
export const isDecision = (entry: QueueEntry): boolean =>
  entry.kind === "other" && viewOfCategory(entry.item.category) === "decisions";

export function housekeeping(item: WorklistItem) {
  if (item.source === "meeting_outcome") return "outcomes";
  if (item.source === "domain_question" || item.batch?.key === "duplicates")
    return "cleanup";
  return undefined;
}

// Only older responses need a display mode inferred from the raw review.
export function planMode(data: HomeDeals) {
  if (data.plan?.mode === "dated" && !data.plan.as_of) return "working";
  if (data.plan) return data.plan.mode;
  if (data.priority_order) return "working";
  const review = data.review;
  if (!review) return;
  if (review.coverage === "unavailable") return "unavailable";
  if (review.coverage === "pending") return review.as_of ? "dated" : "working";
  return "personal";
}

type Decision = components["schemas"]["HomeDecision"];
export type ActiveDecision = Decision & { action: "act" | "check" };

function actionable(d: Decision): d is ActiveDecision {
  return (d.action === "act" || d.action === "check") && !!d.why.trim();
}

export function activeDecisions(data: HomeDeals | undefined): ActiveDecision[] {
  if (!data) return [];
  const mode = planMode(data);
  if (mode !== "personal" && mode !== "dated") return [];
  if (data.plan) return data.plan.items.filter(actionable);
  const review = data.review;
  if (!review) return [];
  return review.decisions
    .filter(actionable)
    .sort(
      (a, b) =>
        Number(b.obligation === review.first) -
        Number(a.obligation === review.first),
    );
}

/** A paused deal, or one booked to wait, asks nothing of the reader today. */
export const dealDeferred = (deal: HomeDealRow) =>
  deal.pause_ends_at || (deal.state === "scheduled" && !deal.private_check);

function priorityRank(order: readonly { obligation: string }[]) {
  const positions = new Map<string, number>();
  order.forEach(({ obligation }, index) => {
    if (!positions.has(obligation)) positions.set(obligation, index);
  });
  return (key: string) => positions.get(key) ?? Infinity;
}

// A task and its deal can both have advice. The earlier decision wins.
export function dealActions(active: ActiveDecision[]) {
  const rank = priorityRank(active);
  return (deal: HomeDealRow) => {
    if (dealDeferred(deal)) return;
    if (deal.private_check) return "check";
    const task = deal.action?.task_id;
    const own = rank(`deal:${deal.id}`);
    const at = task ? Math.min(own, rank(`activity:${task}`)) : own;
    return active[at]?.action;
  };
}

function dealEntries(rows: HomeDeals["deals"], active: ActiveDecision[]) {
  const deals: QueueEntry[] = [];
  const actionFor = dealActions(active);
  for (const deal of [...rows].sort((a, b) => a.rank - b.rank)) {
    if (dealDeferred(deal)) continue;
    const key = `deal:${deal.id}`;
    const action = actionFor(deal);
    // An internal check needs no permission to contact the buyer.
    if (
      action !== "check" &&
      !(isFullRow(deal.state) && deal.counts_for_today && readersOwn(deal))
    )
      continue;
    deals.push({
      key,
      kind: "deal",
      deal,
      at: deal.due?.at,
      reviewAction: action,
    });
  }
  return deals;
}

export function buildQueue(data: HomeDeals | undefined): QueueEntry[] {
  if (!data) return [];
  const active = activeDecisions(data);
  const position = priorityRank(data.priority_order ?? active);
  const deals = dealEntries(data.deals, active);
  const leads: QueueEntry[] = leadsInHomeOrder(data.leads.rows).map((lead) => ({
    key: `lead:${lead.id}`,
    kind: "lead" as const,
    lead,
    at: leadQueueAt(lead),
  }));
  const others: QueueEntry[] = currentRows(data.other_work)
    .filter((item) => dueToday(item))
    .map((item) => ({
      key: rowKey(item),
      kind: "other" as const,
      item,
      at: item.due_at ?? undefined,
    }));
  const entries = groupWork([...deals, ...leads, ...others]);
  const rank = (entry: QueueEntry) =>
    Math.min(...queueKeys(entry).map(position));
  return byDeadline(entries).sort((a, b) => rank(a) - rank(b));
}

// A reschedule supersedes the previous deadline even when the task left Today.
export function currentRows(rows: readonly WorklistItem[]) {
  const latest = new Map<string, number>();
  for (const row of rows) {
    if (row.source === "task" && row.version !== undefined && !row.batch)
      latest.set(row.id, Math.max(latest.get(row.id) ?? 0, row.version));
  }
  return rows.filter(
    (row) =>
      row.source !== "task" ||
      row.batch ||
      !latest.has(row.id) ||
      row.version === latest.get(row.id),
  );
}

export function queueKeys(entry: QueueEntry) {
  return [
    entry.key,
    reviewKey(entry),
    ...(entry.kind === "deal" ? (entry.aliases ?? []) : []),
  ];
}

export function namesEntry(entry: QueueEntry, key: string | null) {
  return key !== null && queueKeys(entry).includes(key);
}

function earliest(a?: string, b?: string) {
  if (!a || !Number.isFinite(Date.parse(a)))
    return b && Number.isFinite(Date.parse(b)) ? b : undefined;
  return b && Date.parse(b) < Date.parse(a) ? b : a;
}

function sameOwner(task: WorklistItem | undefined, owner?: string | null) {
  return (
    !task?.owner ||
    (task.owner.kind === "user" && (!owner || task.owner.id === owner))
  );
}

function combine(prior: QueueEntry, entry: QueueEntry): QueueEntry | undefined {
  const at = earliest(prior.at, entry.at);
  if (prior.kind !== "deal") {
    const newer =
      prior.kind === "other" &&
      entry.kind === "other" &&
      (entry.item.version ?? 0) > (prior.item.version ?? 0);
    return { ...(newer ? entry : prior), at };
  }
  const task = entry.kind === "other" ? entry.item : undefined;
  if (!sameOwner(task, prior.deal.source.task_assignee_id)) return undefined;
  const current = task ?? prior.task;
  return {
    ...prior,
    at,
    task: current,
    aliases: [...new Set([...(prior.aliases ?? []), entry.key])],
  };
}

// Only an exact task can supply mutation rights. A check with a colleague
// and that colleague's own work have different audiences.
function groupWork(rows: QueueEntry[]) {
  const groups = new Map<string, QueueEntry>();
  for (const entry of rows) {
    const key =
      entry.kind === "deal" && entry.reviewAction === "check"
        ? entry.key
        : reviewKey(entry);
    const prior = groups.get(key);
    if (!prior) {
      groups.set(key, entry);
      continue;
    }
    const merged = combine(prior, entry);
    if (merged) groups.set(key, merged);
    else {
      if (prior.kind === "deal")
        groups.set(key, { ...prior, separateTask: true });
      groups.set(entry.key, entry);
    }
  }
  return [...groups.values()];
}

/** The obligation a published review names for this queue entry. */
export function reviewKey(entry: QueueEntry): string {
  if (
    entry.kind === "deal" &&
    !entry.separateTask &&
    entry.deal.action?.task_id
  )
    return `activity:${entry.deal.action.task_id}`;
  if (entry.kind === "other") return workKey(entry.item) ?? entry.key;
  return entry.key;
}

export function workKey({ source, id }: WorklistItem) {
  if (source === "awaiting_reply") return `sent:${id}`;
  if (source === "customer_waiting") return `mail:${id}`;
  if (source === "task" || source === "conversation_claim")
    return `activity:${id}`;
  return undefined;
}

function byDeadline(all: readonly QueueEntry[]): QueueEntry[] {
  const dated = all
    .filter((entry) => entry.at)
    .sort((a, b) => Date.parse(a.at ?? "") - Date.parse(b.at ?? ""));
  return [...dated, ...all.filter((entry) => !entry.at)];
}

/** What comes next once the queue is done. */
export type Commitment = Readonly<{
  at: string;
  deal?: HomeDealRow;
  item?: WorklistItem;
  lead?: HomeLeadRow;
  /** When the earliest task among the leads that owe nothing today comes due. */
  folded?: string;
}>;

/** The nearest commitment outside the queue: a waiting or scheduled deal, a lead's next attempt, or later work. */
export function nextCommitment(
  data: HomeDeals | undefined,
  queue: readonly QueueEntry[],
  now: number,
): Commitment | undefined {
  if (!data) return undefined;
  const inQueue = new Set(queue.flatMap(queueKeys));
  const coming: Commitment[] = [];
  for (const deal of data.deals) {
    if (
      !readersOwn(deal) ||
      inQueue.has(`deal:${deal.id}`) ||
      deal.pause_ends_at ||
      !deal.due
    )
      continue;
    coming.push({ deal, at: deal.due.at });
  }
  for (const item of currentRows(data.other_work)) {
    if (
      !item.due_at ||
      inQueue.has(rowKey(item)) ||
      (item.source === "task" && inQueue.has(`activity:${item.id}`))
    )
      continue;
    coming.push({ item, at: item.due_at });
  }
  for (const lead of data.leads.rows) {
    const at = lead.next_attempt?.at;
    if (inQueue.has(`lead:${lead.id}`) || !at) continue;
    coming.push({ lead, at });
  }
  const folded = data.leads.folded?.next_due_at;
  if (folded) coming.push({ folded, at: folded });
  return coming
    .filter((c) => Date.parse(c.at) > now)
    .sort((a, b) => Date.parse(a.at) - Date.parse(b.at))[0];
}

// A promise names the contact who heard it. The next action can involve someone else.
export function taskContactMode(data: HomeDeals | undefined, id: string) {
  if (
    activeDecisions(data).some(
      (d) => d.obligation === `activity:${id}` && d.action === "check",
    )
  )
    return "none";
  const task = currentRows(data?.other_work ?? []).find(
    (row) => row.source === "task" && row.id === id,
  );
  return task?.promise_recipients?.length ? "menu" : undefined;
}
