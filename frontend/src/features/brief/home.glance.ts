// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Locale } from "../../i18n";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { isFullRow } from "./home.model";
import { buildQueue } from "./home.queue";

/** Entries shown before "more": a fold line counts as one. */
export const GLANCE_ROWS = 5;

const FOLD_FROM = 3;

/** The Worklist entry a deal opens on: the task its action names, else the deal. */
export function dealQueueKey(deal: HomeDealRow): string {
  return deal.action?.kind === "open_task"
    ? `task:${deal.action.task_id}`
    : `deal:${deal.id}`;
}

/** The drawer's order, so Home and the Worklist list a deal in the same place. */
export function dealsAtGlance(
  data: HomeDeals,
  now: number,
  locale: Locale,
  zone: string,
): Readonly<{ needYou: HomeDealRow[]; quiet: HomeDealRow[] }> {
  const queued = buildQueue(data, now, locale, zone).flatMap((entry) =>
    entry.kind === "deal" ? [entry.deal] : [],
  );
  const inQueue = new Set(queued.map((deal) => deal.id));
  const ranked = [...data.deals].sort((a, b) => a.rank - b.rank);
  return {
    needYou: [
      ...queued,
      ...ranked.filter(
        (deal) => isFullRow(deal.state) && !inQueue.has(deal.id),
      ),
    ],
    quiet: ranked.filter((deal) => !isFullRow(deal.state)),
  };
}

export type Folded<Row> =
  | Readonly<{ kind: "row"; row: Row }>
  | Readonly<{ kind: "fold"; key: string; rows: readonly Row[] }>;

export function foldAlike<Row>(
  rows: readonly Row[],
  keyOf: (row: Row) => string,
  open: ReadonlySet<string> = new Set(),
): Folded<Row>[] {
  const groups = new Map<string, Row[]>();
  for (const row of rows) {
    const key = keyOf(row);
    groups.set(key, [...(groups.get(key) ?? []), row]);
  }
  const placed = new Set<string>();
  const out: Folded<Row>[] = [];
  for (const row of rows) {
    const key = keyOf(row);
    const group = groups.get(key) ?? [row];
    if (group.length < FOLD_FROM || open.has(key)) {
      out.push({ kind: "row", row });
    } else if (!placed.has(key)) {
      placed.add(key);
      out.push({ kind: "fold", key, rows: group });
    }
  }
  return out;
}

/** Briefs first, then the lines that fold the rest, which read as "more". */
export function briefsFirst<Row>(
  entries: readonly Folded<Row>[],
): Folded<Row>[] {
  return [
    ...entries.filter((entry) => entry.kind === "row"),
    ...entries.filter((entry) => entry.kind === "fold"),
  ];
}

export function glanceOf<Row>(
  entries: readonly Folded<Row>[],
  all: boolean,
): Readonly<{ shown: Folded<Row>[]; hiddenRows: number }> {
  if (all) return { shown: [...entries], hiddenRows: 0 };
  const hidden = entries.slice(GLANCE_ROWS);
  return {
    shown: entries.slice(0, GLANCE_ROWS),
    hiddenRows: hidden.reduce(
      (sum, entry) => sum + (entry.kind === "fold" ? entry.rows.length : 1),
      0,
    ),
  };
}
