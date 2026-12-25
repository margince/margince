// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { itemKind } from "../../lib/workkind";
import { isPinned } from "./worklist.pinmark";
import type { WorklistItem } from "./worklist.queries";

// The headings Today draws, and which rows sit under each. A heading labels each
// consecutive run of one band, so a loaded page only adds rows after the last.

type Band = NonNullable<WorklistItem["band"]>;

type BandRun = { name: Band; items: [WorklistItem, ...WorklistItem[]] };

// The queue as runs of consecutive rows naming one band, in the server's order.
// A band this build cannot place keeps its rows where they were ranked. A row an
// older server sent with no band is real work, so it comes last.
function bandRuns(queue: readonly WorklistItem[]): BandRun[] {
  const runs: BandRun[] = [];
  const banded = queue.filter((item) => item.band);
  const loose = queue.filter((item) => !item.band);
  for (const item of [...banded, ...loose]) {
    const name = item.band ?? "more";
    const open = runs.at(-1);
    if (open?.name === name) open.items.push(item);
    else runs.push({ name, items: [item] });
  }
  return runs;
}

/** One group of Today: a band, or the mails we sent that wait for an answer. */
export type TodayGroup = Readonly<{
  name: Band | "follow";
  items: readonly WorklistItem[];
}>;

// A mail that waits for an answer, unless the reader keeps it on top.
const waitsForThem = (item: WorklistItem) =>
  itemKind(item) === "follow" && !isPinned(item);

/**
 * Today's groups: the server's bands in the queue's order, and after Now the
 * mails that wait for an answer, whichever band they were ranked in.
 */
export function todayGroups(queue: readonly WorklistItem[]): TodayGroup[] {
  const bands = bandRuns(queue.filter((item) => !waitsForThem(item)));
  const follow = queue.filter(waitsForThem);
  if (follow.length === 0) return bands;
  const afterNow = bands.findLastIndex(({ name }) => name === "now") + 1;
  return [
    ...bands.slice(0, afterNow),
    { name: "follow", items: follow },
    ...bands.slice(afterNow),
  ];
}

/**
 * The groups that earn a heading, which is a narrower set than the wire's.
 *
 * `overdue` and `today` are deliberately absent: they draw under the band's own
 * heading. They have no copy key, and the type says so. `none` heads the
 * undated backlog, after the dated upcoming work.
 */
export type HeadedDueGroup = "tomorrow" | "this_week" | "later" | "none";

/** One run of rows inside a band that share a due group. */
export type DueRun = {
  /** Absent on rows carrying no deadline, which draw under no sub-heading. */
  group?: HeadedDueGroup;
  items: [WorklistItem, ...WorklistItem[]];
};

/** The copy key for a run's heading, so the caller never builds one by hand. */
export function dueRunHeading(group: HeadedDueGroup) {
  return `worklist.dueGroup.${group}` as const;
}

/**
 * A band's rows split into consecutive runs by the day their work is due.
 *
 * Consecutive, never regrouped: the server ranks the queue and the page draws
 * the order it is given, so this only ever names a boundary the ranking already
 * put there. Sorting here would let the page disagree with the counts above it.
 *
 * Overdue and today's work carry no sub-heading — the band's own heading
 * already says that is what it is — so only the runs a reader would otherwise
 * mistake for today get one.
 */
export function dueRuns(items: readonly WorklistItem[]): DueRun[] {
  const runs: DueRun[] = [];
  for (const item of items) {
    const group = headedDueGroup(item.due_group);
    const open = runs.at(-1);
    if (open && open.group === group) {
      open.items.push(item);
      continue;
    }
    runs.push({ group, items: [item] });
  }
  return runs;
}

/**
 * Which groups earn a heading of their own.
 *
 * A row with no group, an overdue one and today's all draw under the band
 * heading, so they share one unlabelled run rather than three.
 */
function headedDueGroup(
  group: WorklistItem["due_group"],
): HeadedDueGroup | undefined {
  if (!group || group === "overdue" || group === "today") {
    return undefined;
  }
  return group;
}
