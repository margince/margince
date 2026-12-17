// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMemo } from "react";
import { calendarDay } from "../../format/calendarday";
import { useNow } from "../../format/now";
import { useLocale } from "../../i18n";
import { readersOwn } from "../../lib/homedealrow";
import { type HomeDeals, useHomeDeals } from "../../lib/homedeals";
import { useViewerZone } from "../../lib/viewerzone";
import { dailyFront } from "./daily.model";
import { focusRound, type Round, useRoundStart } from "./daily.round";
import { buildQueue, isDecision, type QueueEntry } from "./home.queue";

export type DrawerView =
  | "focus"
  | "today"
  | "deals"
  | "leads"
  | "decisions"
  | "waiting"
  | "system";

/** A tab of the drawer that lists rows. */
export type ListView = Exclude<DrawerView, "system">;

/** A sent mail whose reply has not come, as Home's Other work files it under Waiting. */
const awaitsReply = (entry: QueueEntry): boolean =>
  entry.kind === "other" && entry.item.source === "awaiting_reply";

/**
 * Work that waits on someone else: the day's sent mails still unanswered, then
 * the reader's own deals in Waiting, which the day's queue leaves out.
 */
function waitingOf(
  data: HomeDeals | undefined,
  queue: readonly QueueEntry[],
): QueueEntry[] {
  const deals = [...(data?.deals ?? [])]
    .filter((deal) => deal.state === "waiting" && readersOwn(deal))
    .sort((a, b) => a.rank - b.rank)
    .map((deal) => ({
      key: `deal:${deal.id}`,
      kind: "deal" as const,
      deal,
      at: deal.due?.at,
    }));
  return [...queue.filter(awaitsReply), ...deals];
}

/** The queue as the drawer holds it, from Home's own read: opening it asks for nothing. */
export function useDrawerRead() {
  const query = useHomeDeals();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const data = query.data;
  const queue = useMemo(
    () => buildQueue(data, now, locale, zone),
    [data, now, locale, zone],
  );
  const waiting = useMemo(() => waitingOf(data, queue), [data, queue]);
  // A cache patch moves dataUpdatedAt, so the age comes from the server's own read time.
  const staleSince =
    query.isRefetchError && data ? Date.parse(data.as_of) : undefined;
  const day = calendarDay(new Date(now), zone);
  const start = useRoundStart(day);
  const stale = staleSince !== undefined;
  const proposal = useMemo(
    () => dailyFront(data, queue, stale).round,
    [data, queue, stale],
  );
  return {
    data,
    queue,
    waiting,
    now,
    staleSince,
    round: focusRound(start, proposal, queue),
    proposal,
    day,
  };
}

export type DrawerRead = ReturnType<typeof useDrawerRead>;

/** The rows a tab lists. Focus lists its round; Waiting lists work outside the day's queue too. */
export function rowsOf(
  view: ListView,
  read: Readonly<{
    queue: readonly QueueEntry[];
    round: Round;
    waiting: readonly QueueEntry[];
  }>,
): readonly QueueEntry[] {
  const { queue } = read;
  switch (view) {
    case "focus":
      return read.round.rows;
    case "deals":
      return queue.filter((entry) => entry.kind === "deal");
    case "leads":
      return queue.filter((entry) => entry.kind === "lead");
    case "decisions":
      return queue.filter(isDecision);
    case "waiting":
      return read.waiting;
    default:
      return queue;
  }
}
