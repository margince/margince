// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import type { Locale } from "../../i18n";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { dueToday } from "../../lib/homerows";
import { viewOfCategory } from "../../lib/worklistviews";
import { isFullRow } from "./home.model";
import { rowKey } from "./home.otherdue";
import {
  type HomeLeadRow,
  leadQueueTimes,
  leadsInHomeOrder,
} from "./homeleadrow";

type WorklistItem = components["schemas"]["WorklistItem"];

/** One row of the drawer's queue: a deal that needs the reader or a piece of other work. */
export type QueueEntry =
  | Readonly<{
      key: string;
      kind: "deal";
      deal: HomeDealRow;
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

/** A system notice is no work of the reader's: it is printed in Notices, never as a story. */
export const isNotice = (item: WorklistItem): boolean =>
  item.category === "system";

/** A decision is Other work in the category the Worklist files under Decisions, whatever its source. */
export const isDecision = (entry: QueueEntry): boolean =>
  entry.kind === "other" && viewOfCategory(entry.item.category) === "decisions";

/**
 * The drawer's queue: the same items Home counts on "Work through". Deals in
 * Act now, Suggested and Review that have a permitted channel, and other work
 * due today. The item with the earliest deadline is first, whoever set it, so
 * a first reply due in five minutes comes before a callback due at 11:00.
 * Items without a deadline follow in Home's order: deals, leads, other work.
 * Waiting and scheduled deals are not in it.
 */
export function buildQueue(
  data: HomeDeals | undefined,
  _now: number,
  _locale: Locale,
  _zone: string,
): QueueEntry[] {
  if (!data) return [];
  const deals: QueueEntry[] = [...data.deals]
    .sort((a, b) => a.rank - b.rank)
    .filter((deal) => isFullRow(deal.state) && deal.counts_for_today)
    .map((deal) => ({
      key: `deal:${deal.id}`,
      kind: "deal" as const,
      deal,
      at: deal.due?.at,
    }));
  const leadTimes = leadQueueTimes(data.leads.rows);
  const leads: QueueEntry[] = leadsInHomeOrder(data.leads.rows).map((lead) => ({
    key: `lead:${lead.id}`,
    kind: "lead" as const,
    lead,
    at: leadTimes.get(lead.id),
  }));
  const others: QueueEntry[] = data.other_work
    .filter((item) => dueToday(item))
    .map((item) => ({
      key: rowKey(item),
      kind: "other" as const,
      item,
      at: item.due_at ?? undefined,
    }));
  const colleagues = (entry: QueueEntry) =>
    entry.kind === "deal" && !readersOwn(entry.deal);
  const mine = [...deals, ...leads, ...others];
  // The reader's own items come first, then a colleague's deals, each group
  // by deadline with the undated in Home's order.
  return [
    ...byDeadline(mine.filter((entry) => !colleagues(entry))),
    ...byDeadline(mine.filter(colleagues)),
  ];
}

const readersOwn = (deal: HomeDealRow): boolean =>
  deal.reader_role === "deal_owner" || deal.reader_role === "both";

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
  const inQueue = new Set(queue.map((entry) => entry.key));
  const coming: Commitment[] = [];
  for (const deal of data.deals) {
    if (inQueue.has(`deal:${deal.id}`) || !deal.due) continue;
    coming.push({ deal, at: deal.due.at });
  }
  for (const item of data.other_work) {
    if (inQueue.has(rowKey(item)) || !item.due_at) continue;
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
