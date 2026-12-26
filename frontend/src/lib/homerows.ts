// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The reader's own action on a row Home lists. Home leaves the row at once, and
// its counts follow. Once the write answered, the server's Home is read again.
// A failed write so brings the row back from the server, not a kept copy.

import type { QueryClient } from "@tanstack/react-query";
import type { components } from "../api/schema";
import { healthScope } from "./healthscopekey";
import {
  type HomeDealRow,
  type HomeDealState,
  type HomeDeals,
  homeDealsKeyFor,
} from "./homedeals";
import { valueFor } from "./labelfor";
import { sessionOptions } from "./session";
import { viewOfCategory } from "./worklistviews";

type Worklist = components["schemas"]["Worklist"];
type WorklistItem = components["schemas"]["WorklistItem"];
type WorklistFocus = components["schemas"]["WorklistFocus"];

/** A row by its identity: the lanes mint ids independently, so both parts count. */
export type HomeRow = Readonly<{ source: string; id: string }>;

/**
 * A Worklist page without the rows. Focus loses their counts too. A cached
 * page of another shape under the same prefix ("Done for you") passes as is.
 */
export function withoutRows(rows: readonly HomeRow[]) {
  const leaves = (item: WorklistItem) =>
    rows.some((row) => row.id === item.id && row.source === item.source);
  return (page: Worklist): Worklist =>
    !Array.isArray(page.queue)
      ? page
      : {
          ...page,
          queue: page.queue.filter((item) => !leaves(item)),
          ...(page.focus ? { focus: focusWithout(page.focus, leaves) } : {}),
        };
}

/**
 * The counts lose each shown card that left, so Home's sentence names only what stays.
 * A row past the six shown keeps its count until the day is read again.
 */
function focusWithout(
  focus: WorklistFocus,
  leaves: (item: WorklistItem) => boolean,
): WorklistFocus {
  const left = focus.items.filter(leaves);
  if (left.length === 0) return focus;
  const byCategory = focus.by_category
    ?.map((count) => ({
      ...count,
      total:
        count.total - left.filter((i) => i.category === count.category).length,
    }))
    .filter((count) => count.total > 0);
  return {
    ...focus,
    items: focus.items.filter((i) => !leaves(i)),
    total: Math.max(0, focus.total - left.length),
    ...(byCategory ? { by_category: byCategory } : {}),
  };
}

/**
 * Whether the server counts an Other work item as due today. A decision always
 * is, since its date is when it expires. So is an item with no date, or one
 * whose due group is overdue or today. Mirrors `DueOnHomeDay` in
 * backend/internal/compose/attention/homedealsparts.go.
 */
export function dueToday(item: WorklistItem): boolean {
  if (!item.due_at || viewOfCategory(item.category) === "decisions") {
    return true;
  }
  return item.due_group === "overdue" || item.due_group === "today";
}

function withoutPlanItems(home: HomeDeals, keys: readonly string[]): HomeDeals {
  const plan = home.plan;
  if (!plan) return home;
  const items = plan.items.filter((item) => !keys.includes(item.obligation));
  if (items.length === plan.items.length) return home;
  return {
    ...home,
    plan: { ...plan, items, mode: items.length ? plan.mode : "working" },
  };
}

export function leadReplies(home: HomeDeals) {
  const replies = new Map<string, HomeDeals["leads"]["rows"][number]>();
  for (const lead of home.leads.rows) {
    if (lead.state === "reply_due" && lead.last_inbound_id)
      replies.set(lead.last_inbound_id, lead);
  }
  return replies;
}

export function workKey({ source, id }: HomeRow) {
  if (source === "awaiting_reply") return `sent:${id}`;
  if (source === "customer_waiting") return `mail:${id}`;
  if (source === "task" || source === "conversation_claim")
    return `activity:${id}`;
  return "";
}

/**
 * Home's read without the rows, matched by source and id. The counts follow
 * the rows that were due today, so the sentence and the button name only what
 * stays. A task that is a deal's main action also takes that deal out of the
 * day's work. The deal stays listed without that action and no longer counts
 * for today. The queue, the counts and the recommendation that named the task
 * drop it. The next read brings back any row that returns.
 */
export function homeWithoutRows(
  rows: readonly HomeRow[],
  original: HomeDeals,
): HomeDeals {
  const home = withoutPlanItems(original, rows.map(workKey));
  const named = (item: { id: string }, source: string) =>
    rows.some((row) => row.id === item.id && row.source === source);
  const gone = home.other_work.filter((item) => named(item, item.source));
  const linked = home.deals.filter(
    (deal) =>
      deal.action?.kind === "open_task" &&
      !!deal.action.task_id &&
      named({ id: deal.action.task_id }, "task"),
  );
  const settled = linked.filter(needsReaderNow);
  if (gone.length === 0 && linked.length === 0) return home;
  const replies = leadReplies(home);
  const today = gone.filter(
    (item) =>
      dueToday(item) &&
      !(item.source === "customer_waiting" && replies.has(item.id)) &&
      !(
        item.source === "task" &&
        settled.some((deal) => deal.action?.task_id === item.id)
      ),
  ).length;
  const remainingChecks = settled.filter(
    (deal) => !deal.separate_task && hasDealCheck(home, deal.id),
  ).length;
  const suggested = settled.filter(
    (row) => shareOf(row, home).suggested,
  ).length;
  const needYou = settled.length - suggested;
  return {
    ...home,
    deals: home.deals.map((deal) =>
      linked.includes(deal)
        ? {
            ...deal,
            action: undefined,
            due: deal.due?.owner === "seller" ? undefined : deal.due,
            source:
              deal.source.kind === "task" ? { kind: "none" } : deal.source,
            separate_task: undefined,
            counts_for_today: false,
          }
        : deal,
    ),
    other_work: home.other_work.filter((item) => !gone.includes(item)),
    counts: {
      ...home.counts,
      deals_need_you: Math.max(0, home.counts.deals_need_you - needYou),
      suggested: Math.max(0, home.counts.suggested - suggested),
      other_things: Math.max(0, home.counts.other_things - today),
      work_through: Math.max(
        0,
        home.counts.work_through -
          today -
          needYou -
          suggested +
          remainingChecks,
      ),
    },
  };
}

/**
 * Changes the signed-in seat's cached Home read with `change` and returns the
 * call that reads Home again. Make that call when the write answered, whether
 * it succeeded or not. A refused write so brings the rows back from the server.
 *
 * Only that seat's read is written, never another seat's left from a session
 * change in another tab. Only a query found before the wait is written, and
 * only while the cache still holds it.
 */
export async function patchHome(
  client: QueryClient,
  change: (home: HomeDeals) => HomeDeals,
): Promise<() => void> {
  const seat = healthScope(client.getQueryData(sessionOptions.queryKey));
  if (seat === undefined) return () => {};
  const queryKey = homeDealsKeyFor(seat);
  const cache = client.getQueryCache();
  const found = cache.findAll({ queryKey, exact: true });
  await client.cancelQueries({ queryKey, exact: true });
  for (const query of found) {
    const data = query.state.data as HomeDeals | undefined;
    if (data && cache.get(query.queryHash) === query) {
      client.setQueryData<HomeDeals>(query.queryKey, change(data));
    }
  }
  return () => {
    void client.invalidateQueries({ queryKey, exact: true });
  };
}

/** Takes the rows out of the seat's cached Home read. See `patchHome`. */
export function hideHomeRows(
  client: QueryClient,
  rows: readonly HomeRow[],
): Promise<() => void> {
  return patchHome(client, (home) => homeWithoutRows(rows, home));
}

/** Act now, Suggested and Review are full rows with a button. */
export function isFullRow(state: HomeDealState): boolean {
  return state === "act_now" || state === "suggested" || state === "review";
}

function needsReaderNow(row: HomeDealRow) {
  return (
    row.counts_for_today &&
    !row.pause_ends_at &&
    (row.private_check || isFullRow(row.state))
  );
}

function hasDealCheck(home: HomeDeals, id: string) {
  return home.plan?.items.some(
    (item) => item.obligation === `deal:${id}` && item.action === "check",
  );
}

function shareOf(deal: HomeDealRow, home: HomeDeals) {
  const today = needsReaderNow(deal);
  return {
    separate: Number(
      today
        ? !!deal.separate_task
        : !deal.pause_ends_at &&
            deal.state !== "scheduled" &&
            !!hasDealCheck(home, deal.id),
    ),
    needYou: today && (deal.private_check || deal.state !== "suggested"),
    suggested: today && !deal.private_check && deal.state === "suggested",
  };
}

/**
 * Home's read without a deal that left the day, such as one closed as lost.
 * The counts and the header lose what it stood for. A deal the read does not
 * hold leaves it as it was.
 */
export function homeWithoutDeal(original: HomeDeals, id: string): HomeDeals {
  const home = withoutPlanItems(original, [`deal:${id}`]);
  const old = home.deals.find((deal) => deal.id === id);
  if (!old) return home;
  const share = shareOf(old, original);
  const needYou = Number(share.needYou);
  const suggested = Number(share.suggested);
  const { header, counts } = home;
  const priced = old.amount && old.amount.currency === header.currency;
  return {
    ...home,
    deals: home.deals.filter((deal) => deal.id !== id),
    header: {
      ...header,
      open_deals: Math.max(0, header.open_deals - 1),
      amount_total_minor: priced
        ? Math.max(
            0,
            header.amount_total_minor - (old.amount?.amount_minor ?? 0),
          )
        : header.amount_total_minor,
    },
    counts: {
      ...counts,
      open_deals: Math.max(0, counts.open_deals - 1),
      deals_need_you: Math.max(0, counts.deals_need_you - needYou),
      suggested: Math.max(0, counts.suggested - suggested),
      work_through: Math.max(
        0,
        counts.work_through - needYou - suggested - share.separate,
      ),
      by_state: {
        ...counts.by_state,
        [old.state]: Math.max(0, valueFor(counts.by_state, old.state, 0) - 1),
      },
    },
  };
}

/**
 * Home's read without a lead that left Leads, such as one closed as not
 * interested or turned into a deal. The count of leads that need the seller
 * follows the row. A lead the read does not hold leaves it as it was.
 */
export function homeWithoutLead(original: HomeDeals, id: string): HomeDeals {
  const home = withoutPlanItems(original, [`lead:${id}`]);
  const rows = home.leads.rows.filter((lead) => lead.id !== id);
  if (rows.length === home.leads.rows.length) return home;
  return {
    ...home,
    leads: { ...home.leads, rows },
    counts: {
      ...home.counts,
      leads_need_you: Math.max(0, home.counts.leads_need_you - 1),
      work_through: Math.max(0, home.counts.work_through - 1),
    },
  };
}

/**
 * Home's read once the seller answered a deal's request. The deal stays listed
 * and leaves the day's work. With another open request it stays in the work, and
 * the next read names that one.
 */
export function homeWithAnswered(home: HomeDeals, id: string): HomeDeals {
  const deal = home.deals.find((row) => row.id === id);
  return !deal || deal.more_requests > 0
    ? home
    : homeWithDeal(home, { ...deal, counts_for_today: false });
}

/**
 * Home's read with one deal row replaced by the row a write answered. The row
 * keeps its place in the order, because the answer carries none. The counts
 * move by what the row stood for before and what it stands for now. A deal the
 * read does not hold stays out until the next read brings it.
 */
export function homeWithDeal(home: HomeDeals, row: HomeDealRow): HomeDeals {
  const old = home.deals.find((deal) => deal.id === row.id);
  const updated =
    row.pause_ends_at ||
    row.state === "scheduled" ||
    (old?.counts_for_today && !row.counts_for_today)
      ? withoutPlanItems(home, [`deal:${row.id}`])
      : home;
  if (!old) return updated;
  const preserveCheck =
    old.separate_task &&
    row.separate_task === undefined &&
    updated === home &&
    needsReaderNow(row) &&
    !row.private_check &&
    row.action?.task_id &&
    old.action?.task_id === row.action.task_id &&
    hasDealCheck(home, row.id);
  const replacement = preserveCheck ? { ...row, separate_task: true } : row;
  const was = shareOf(old, home);
  const now = shareOf(replacement, updated);
  const needYou = Number(now.needYou) - Number(was.needYou);
  const suggested = Number(now.suggested) - Number(was.suggested);
  const { by_state: states } = home.counts;
  const moved = (state: HomeDealState) =>
    Math.max(
      0,
      valueFor(states, state, 0) +
        Number(row.state === state) -
        Number(old.state === state),
    );
  return {
    ...updated,
    deals: home.deals.map((deal) =>
      deal.id === row.id ? { ...replacement, rank: old.rank } : deal,
    ),
    counts: {
      ...home.counts,
      deals_need_you: Math.max(0, home.counts.deals_need_you + needYou),
      suggested: Math.max(0, home.counts.suggested + suggested),
      work_through: Math.max(
        0,
        home.counts.work_through +
          needYou +
          suggested +
          now.separate -
          was.separate,
      ),
      by_state: {
        act_now: moved("act_now"),
        suggested: moved("suggested"),
        review: moved("review"),
        scheduled: moved("scheduled"),
        waiting: moved("waiting"),
      },
    },
  };
}
