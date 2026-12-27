// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { readersOwn } from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { dueToday, isFullRow, leadReplies, workKey } from "../../lib/homerows";
import { reviewCopy } from "../../lib/reviewcopy";
import { viewOfCategory } from "../../lib/worklistviews";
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
      leadKey?: string;
      at?: string;
    }>;

/** A decision is Other work in the category the Worklist files under Decisions, whatever its source. */
export const isDecision = (entry: QueueEntry): boolean =>
  entry.kind === "other" && viewOfCategory(entry.item.category) === "decisions";

export const isSeparateDealTask = (entry: QueueEntry) =>
  entry.kind === "deal" && entry.key.startsWith("activity:");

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
  const rows = (data.plan?.items ?? data.review?.decisions ?? []).filter(
    actionable,
  );
  const first = data.review?.first;
  if (!data.plan && first)
    rows.sort(
      (a, b) => Number(b.obligation === first) - Number(a.obligation === first),
    );
  return rows;
}

/** A paused deal, or one booked to wait, asks nothing of the reader today. */
export const dealDeferred = (deal: HomeDealRow) =>
  deal.pause_ends_at || (deal.state === "scheduled" && !deal.private_check);

type Priority = { rank: number; decision?: ActiveDecision };
export type Priorities = ReadonlyMap<string, Priority>;

// A live promotion can put a task ahead of the deal that carries it.
export function homePriorities(data: HomeDeals | undefined): Priorities {
  const active = activeDecisions(data);
  // Match the server's first valid decision for repeated obligations.
  const saved = new Map(
    active.map((d) => [d.obligation, d] as const).reverse(),
  );
  const priorities = new Map<string, Priority>();
  for (const ref of data?.priority_order ?? active) {
    const key = ref.obligation;
    const live = "origin" in ref && ref.origin === "live";
    const decision = live ? undefined : saved.get(key);
    if (!priorities.has(key) && (live || decision))
      priorities.set(key, {
        rank: priorities.size,
        decision,
      });
  }
  return priorities;
}

function hasSellerTask(deal: HomeDealRow) {
  return (
    !deal.private_check &&
    deal.action?.task_id &&
    (deal.source.kind === "task" || deal.due?.owner === "seller") &&
    !deal.source.task_assignee_id
  );
}

export function dealPriority(deal: HomeDealRow, priorities: Priorities) {
  if (dealDeferred(deal)) return;
  const own = priorities.get(`deal:${deal.id}`);
  const task = deal.action?.task_id
    ? priorities.get(`activity:${deal.action.task_id}`)
    : undefined;
  if (
    own?.decision?.action === "check" &&
    hasSellerTask(deal) &&
    (task?.decision?.action !== "check" || task.decision.priority_only)
  )
    return {
      rank: own.rank,
      action: own.decision.action,
      independent: own.decision,
    };
  const rank = Math.min(own?.rank ?? Infinity, task?.rank ?? Infinity);
  // A live signal changes position without cancelling a supported check.
  const decision =
    task?.rank === rank
      ? (task.decision ?? own?.decision)
      : (own?.decision ?? task?.decision);
  if (
    decision?.priority_only &&
    decision === task?.decision &&
    deal.action?.kind === "open_task" &&
    !deal.private_check
  )
    return {
      rank,
      action:
        own?.decision?.action === "check" ? own.decision.action : undefined,
    };
  return {
    rank,
    action: deal.private_check ? ("check" as const) : decision?.action,
  };
}

// A colleague check must not carry the seller's task, instructions or deadline.
function independentCheck(
  deal: HomeDealRow,
  check: ActiveDecision,
): HomeDealRow {
  return {
    ...deal,
    due: undefined,
    action: undefined,
    private_check: true,
    source: { kind: "review" },
    sentence: check.priority_only
      ? { ...deal.sentence, text: "", made_by: "rule" }
      : {
          ...deal.sentence,
          text:
            reviewCopy(check.why, deal.name) ??
            reviewCopy(check.headline, deal.name) ??
            "",
          made_by: "model",
        },
  };
}

function sellerTaskRow(deal: HomeDealRow, check: ActiveDecision) {
  return deal.sentence.text === check.why ||
    `${deal.name} — ${deal.sentence.text}` === check.why
    ? { ...deal, sentence: { ...deal.sentence, text: "" } }
    : deal;
}

function dealEntries(
  rows: HomeDeals["deals"],
  priorities: Priorities,
  tasks: ReadonlySet<string>,
) {
  const deals: QueueEntry[] = [];
  for (const deal of [...rows].sort((a, b) => a.rank - b.rank)) {
    const pick = dealPriority(deal, priorities);
    if (!pick) continue;
    const key = `deal:${deal.id}`;
    const { action } = pick;
    const sellerAction =
      isFullRow(deal.state) && deal.counts_for_today && readersOwn(deal);
    // An internal check needs no permission to contact the buyer.
    if (action !== "check" && !sellerAction) continue;
    const check = pick.independent;
    // A task covered by a deal can be absent from Other work.
    const task = deal.action?.task_id;
    if (
      check &&
      task &&
      deal.separate_task !== false &&
      !tasks.has(`task:${task}`) &&
      sellerAction
    )
      deals.push({
        kind: "deal",
        key: `activity:${task}`,
        deal: sellerTaskRow(deal, check),
        at: deal.due?.at,
        reviewAction: "act",
      });
    const shown = check ? independentCheck(deal, check) : deal;
    deals.push({
      key,
      kind: "deal",
      deal: shown,
      at: shown.due?.at,
      reviewAction: action,
    });
  }
  return deals;
}

export function leadEntries(data: HomeDeals) {
  return leadsInHomeOrder(data.leads.rows).map((lead) => ({
    key: `lead:${lead.id}`,
    kind: "lead" as const,
    lead,
    at: leadQueueAt(lead),
  }));
}

export function buildQueue(
  data: HomeDeals | undefined,
  priorities = homePriorities(data),
): QueueEntry[] {
  if (!data) return [];
  const position = (key: string) => priorities.get(key)?.rank ?? Infinity;
  const leads = leadEntries(data);
  const replies = leadReplies(data);
  const others = currentRows(data.other_work)
    .filter((item) => dueToday(item))
    .map((item) => {
      const lead =
        item.source === "customer_waiting" ? replies.get(item.id) : undefined;
      return {
        key: rowKey(item),
        leadKey: lead ? `lead:${lead.id}` : undefined,
        kind: "other" as const,
        item,
        at: earliest(item.due_at ?? undefined, lead && leadQueueAt(lead)),
      };
    });
  const deals = dealEntries(
    data.deals,
    priorities,
    new Set(others.map(({ key }) => key)),
  );
  const covered = new Set(others.map(({ leadKey }) => leadKey));
  return groupWork([
    ...deals,
    ...leads.filter((lead) => !covered.has(lead.key)),
    ...others,
  ])
    .map((entry) => ({
      entry,
      rank: Math.min(...queueKeys(entry).map(position)),
      at: entry.at ? Date.parse(entry.at) : Infinity,
    }))
    .sort((a, b) => a.rank - b.rank || a.at - b.at)
    .map(({ entry }) => entry);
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
    ...(entry.kind === "other" && entry.leadKey ? [entry.leadKey] : []),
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
  if (entry.kind === "other") return workKey(entry.item) || entry.key;
  return entry.key;
}

/** What comes next once the queue is done. */
export type Commitment = Readonly<{
  at: string;
  deal?: HomeDealRow;
  item?: WorklistItem;
  lead?: HomeLeadRow;
  /** The leads that owe nothing today, whose earliest task comes due then. */
  folded?: NonNullable<HomeDeals["leads"]["folded"]>;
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
  const { folded } = data.leads;
  if (folded?.next_due_at) coming.push({ folded, at: folded.next_due_at });
  return coming
    .filter((c) => Date.parse(c.at) > now)
    .sort((a, b) => Date.parse(a.at) - Date.parse(b.at))[0];
}

// A promise names the contact who heard it. The next action can involve someone else.
export function taskContactMode(data: HomeDeals | undefined, id: string) {
  const task = currentRows(data?.other_work ?? []).find(
    (row) => row.source === "task" && row.id === id,
  );
  // A saved position is not an instruction to check privately. The current
  // buyer task still decides which actions the seller may take.
  const liveResponse = data?.deals.some(
    (row) =>
      row.action?.kind === "open_task" &&
      row.action.task_id === id &&
      row.separate_task !== false &&
      !row.private_check &&
      !dealDeferred(row) &&
      !row.source.delivery_issue &&
      !row.not_right &&
      row.counts_for_today &&
      readersOwn(row) &&
      task?.subject?.type === "deal" &&
      task.subject.id === row.id &&
      task.source_record?.type === "activity" &&
      (task.task_type === "reply" || task.task_type === "reach_out") &&
      !task.may_be_done &&
      !task.request_check &&
      ((row.source.kind === "request" &&
        row.source.ref?.id === task.source_record.id) ||
        (row.source.kind === "task" && row.source.ref?.id === id)),
  );
  if (
    activeDecisions(data).some(
      (d) =>
        d.obligation === `activity:${id}` &&
        d.action === "check" &&
        (!d.priority_only ||
          (!liveResponse &&
            !data?.deals.some(
              (row) => row.action?.task_id === id && row.separate_task,
            ))),
    )
  )
    return "none";
  return task?.promise_recipients?.length ? "menu" : undefined;
}
