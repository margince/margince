// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import type { Locale } from "../../i18n";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { isFullRow } from "./home.model";
import { dueToday } from "./home.otherdue";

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
      kind: "other";
      item: WorklistItem;
      at?: string;
    }>;

/** A decision is Other work that waits on an approval. */
export const isDecision = (entry: QueueEntry): boolean =>
  entry.kind === "other" && entry.item.source === "approval";

/**
 * The drawer's queue: the same items Home counts on "Work through". Deals in
 * Act now, Suggested and Review that have a permitted channel, and other work
 * due today. The item with the earliest deadline is first, whoever set it.
 * Items without a deadline follow in Home's order: deals, then other work.
 * Waiting and scheduled deals are not in it.
 */
export function buildQueue(
  data: HomeDeals | undefined,
  now: number,
  locale: Locale,
  zone: string,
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
  const others: QueueEntry[] = data.other_work
    .filter((item) => dueToday(item, now, locale, zone))
    .map((item) => ({
      key: `${item.source}:${item.id}`,
      kind: "other" as const,
      item,
      at: item.due_at ?? undefined,
    }));
  const all = [...deals, ...others];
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
}>;

/** The nearest commitment outside the queue: a waiting or scheduled deal, or later work. */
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
    if (inQueue.has(`${item.source}:${item.id}`) || !item.due_at) continue;
    coming.push({ item, at: item.due_at });
  }
  return coming
    .filter((c) => Date.parse(c.at) > now)
    .sort((a, b) => Date.parse(a.at) - Date.parse(b.at))[0];
}
