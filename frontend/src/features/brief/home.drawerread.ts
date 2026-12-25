// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMemo } from "react";
import { calendarDay } from "../../format/calendarday";
import { useNow } from "../../format/now";
import { readersOwn } from "../../lib/homedealrow";
import { type HomeDeals, useHomeDeals } from "../../lib/homedeals";
import { useViewerZone } from "../../lib/viewerzone";
import { WORKLIST_VIEW_PARAM } from "../../lib/worklistrouting";
import { dailyFront } from "./daily.model";
import { leadKey } from "./daily.quiet";
import { focusRound, type Round, useRoundStart } from "./daily.round";
import { everySourceAnswered } from "./home.model";
import { isDecision, type QueueEntry } from "./home.queue";
import { type QueueGroup, queueGroups } from "./home.queuegroups";

export const DRAWER_LISTS = [
  "focus",
  "today",
  "deals",
  "leads",
  "decisions",
  "waiting",
] as const;
export const DRAWER_VIEWS = [...DRAWER_LISTS, "system"] as const;

export type ListView = (typeof DRAWER_LISTS)[number];
export type DrawerView = (typeof DRAWER_VIEWS)[number];

/** The tab the address names, reading an older filter as its tab; anything else is Today. */
export function drawerViewOf(params: ReadonlyMap<string, string>): DrawerView {
  const asked = params.get(WORKLIST_VIEW_PARAM);
  const filter = params.get("filter");
  if (filter === "system" || filter === "decisions") return filter;
  return DRAWER_VIEWS.find((view) => view === asked) ?? "today";
}

/** A sent mail whose reply has not come, as Home's Other work files it under Waiting. */
const awaitsReply = (entry: QueueEntry): boolean =>
  entry.kind === "other" && entry.item.source === "awaiting_reply";

/** Keep the queue's action order and append the reader’s other deals as previews. */
export function drawerDeals(
  data: HomeDeals | undefined,
  queue: readonly QueueEntry[],
): QueueEntry[] {
  const active = queue.filter((entry) => entry.kind === "deal");
  const keys = new Set(active.map((entry) => entry.key));
  const previews = (data?.deals ?? [])
    .filter((deal) => readersOwn(deal) && !keys.has(`deal:${deal.id}`))
    .sort((a, b) => a.rank - b.rank)
    .map((deal) => ({
      key: `deal:${deal.id}`,
      kind: "deal" as const,
      deal,
      at: deal.due?.at,
    }));
  return [...active, ...previews];
}

function useDailyRead() {
  const query = useHomeDeals();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const data = query.data;
  // A cache patch moves dataUpdatedAt, so the age comes from the server's own read time.
  const staleSince =
    query.isRefetchError && data ? Date.parse(data.as_of) : undefined;
  const date = calendarDay(new Date(now), zone);
  // An earlier round cannot outrank a newly published review on the same day.
  const publication = data?.review?.revision ?? data?.review?.as_of;
  const day = publication ? `${date}/${publication}` : date;
  const start = useRoundStart(day);
  const stale = staleSince !== undefined;
  const front = useMemo(() => dailyFront(data, stale), [data, stale]);
  const { queue } = front;
  const complete = !!data && !stale && everySourceAnswered(data.sections);
  return {
    data,
    withdrawn:
      (query.isError && !data) ||
      (data?.sections.deals.state === "failed" &&
        data.sections.leads.state === "failed" &&
        !queue.length &&
        !data.other_work.length),
    queue,
    now,
    staleSince,
    round: focusRound(start, front.round, queue, complete),
    proposal: complete ? front.round : [],
    startKey: leadKey(data, front, stale),
    day,
  };
}

/** The queue as the drawer holds it, from Home's own read: opening it asks for nothing. */
export function useDrawerRead() {
  const read = useDailyRead();
  const { data, queue } = read;
  const deals = useMemo(() => drawerDeals(data, queue), [data, queue]);
  const waiting = useMemo(
    () => [
      ...queue.filter(awaitsReply),
      ...deals.filter(
        (entry) =>
          entry.kind === "deal" &&
          entry.deal.state === "waiting" &&
          entry.reviewAction !== "check",
      ),
    ],
    [queue, deals],
  );
  return { ...read, deals, waiting };
}

export type DrawerRead = ReturnType<typeof useDrawerRead>;

type ListRead = Readonly<{
  queue: readonly QueueEntry[];
  round: Round;
  waiting: readonly QueueEntry[];
  deals: readonly QueueEntry[];
  startKey?: string;
}>;

/** The rows a tab lists, in their groups. */
export const groupsOf = (
  view: ListView,
  read: ListRead,
): readonly QueueGroup[] =>
  queueGroups(view, listed(view, read), read.startKey);

/** The same rows in the order they are drawn, a folded group's rows included. */
export const rowsOf = (view: ListView, read: ListRead) =>
  groupsOf(view, read).flatMap(({ rows }) => rows);

// Focus lists its round. Waiting lists work outside the day's queue too.
function listed(view: ListView, read: ListRead): readonly QueueEntry[] {
  const { queue } = read;
  switch (view) {
    case "focus":
      return read.round.rows;
    case "deals":
      return read.deals;
    case "leads":
      return queue
        .filter((entry) => entry.kind === "lead")
        .sort((a, b) => a.lead.rank - b.lead.rank);
    case "decisions":
      return queue.filter(isDecision);
    case "waiting":
      return read.waiting;
    default:
      return queue;
  }
}
