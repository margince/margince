// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMemo } from "react";
import { calendarDay } from "../../format/calendarday";
import { useNow } from "../../format/now";
import { readersOwn } from "../../lib/homedealrow";
import { type HomeDeals, useHomeDeals } from "../../lib/homedeals";
import { ProblemError } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import { WORKLIST_VIEW_PARAM } from "../../lib/worklistrouting";
import { dailyFront } from "./daily.model";
import { leadKey } from "./daily.quiet";
import { focusRound, useRoundStart } from "./daily.round";
import { everySourceAnswered } from "./home.model";
import {
  isDecision,
  isSeparateDealTask,
  leadEntries,
  type QueueEntry,
} from "./home.queue";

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
  const active = queue.filter(
    (entry) => entry.kind === "deal" && !isSeparateDealTask(entry),
  );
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

export function drawerLists(
  data: HomeDeals | undefined,
  queue: readonly QueueEntry[],
) {
  const deals = drawerDeals(data, queue);
  return {
    today: queue,
    deals,
    leads: data
      ? leadEntries(data)
      : queue.filter((entry) => entry.kind === "lead"),
    decisions: queue.filter(isDecision),
    waiting: [
      ...queue.filter(awaitsReply),
      ...deals.filter(
        (entry) =>
          entry.kind === "deal" &&
          entry.deal.state === "waiting" &&
          entry.reviewAction !== "check",
      ),
    ],
  };
}

export function useDrawerRead() {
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
  const lists = useMemo(() => drawerLists(data, queue), [data, queue]);
  const complete = !!data && !stale && everySourceAnswered(data.sections);
  const round = focusRound(start, front.round, queue, complete);
  return {
    data,
    retry: query.isError && !data ? query.refetch : undefined,
    withdrawn:
      (query.error instanceof ProblemError &&
        (query.error.httpStatus === 401 || query.error.httpStatus === 403)) ||
      (data?.sections.deals.state === "failed" &&
        data.sections.leads.state === "failed" &&
        !queue.length &&
        !data.other_work.length),
    queue,
    now,
    staleSince,
    round,
    lists: { ...lists, focus: round.rows },
    proposal: complete ? front.round : [],
    startKey: leadKey(data, front, stale),
    day,
  };
}

export type DrawerRead = ReturnType<typeof useDrawerRead>;
