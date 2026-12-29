// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  useInfiniteQuery,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { api, FIRST_PAGE } from "../../api/client";
import type { components } from "../../api/schema";
import { type Translator, useT } from "../../i18n";
import { SCHEDULED_SENDS_KEY } from "../../lib/activitykeys";
import { unwrap } from "../../lib/problem";

// The sender's own queue behind "send later", read once and shared.
// The page and the top bar's outbox button share one cache entry and one request.
// This file draws nothing, so the bar can import it without loading the page.

export type ScheduledSend = components["schemas"]["ScheduledSend"];

export type Status = ScheduledSend["status"];

// Which statuses the server will still let a rep move or delete. It mirrors
// the store's own `status IN ('scheduled','held')` predicate.
export const STILL_MOVABLE: ReadonlySet<Status> = new Set<Status>([
  "scheduled",
  "held",
]);

export function offersReschedule(send: ScheduledSend): boolean {
  return STILL_MOVABLE.has(send.status) && !send.channel_provider;
}

/**
 * Whether an Undo can put a moved message back at `now`. A move released a held
 * one for good, and the server refuses a moment already past.
 */
export function undoable(before: ScheduledSend, now = Date.now()): boolean {
  return before.status !== "held" && Date.parse(before.scheduled_at) > now;
}

/** What the row is called: the subject, or a channel reply's own name. */
export function sendTitle(send: ScheduledSend, t: Translator): string {
  return send.channel_provider ? t("sched.channelReply") : send.subject;
}

/** The route this screen answers on, spelled where the queue lives. */
export const SCHEDULED_SCREEN = "scheduled" as const;

const QUEUE_FRESH_MS = 60_000;

/** Every message that is not finished. One read fills Upcoming and Needs you. */
export function useScheduledSends() {
  const t = useT();
  return useQuery({
    queryKey: SCHEDULED_SENDS_KEY,
    queryFn: async () => {
      return unwrap(
        await api.GET("/scheduled-sends", {
          params: { query: { open: true } },
        }),
        t,
      );
    },
    staleTime: QUEUE_FRESH_MS,
    // A message can be held while the rep is on another page.
    refetchInterval: QUEUE_FRESH_MS,
  });
}

const HISTORY_KEY = [...SCHEDULED_SENDS_KEY, "history"] as const;
const HISTORY_PAGE_SIZE = 50;

/** The finished messages, the last closed first, read only while `wanted`. */
export function useScheduledHistory(wanted: boolean) {
  const t = useT();
  const query = useInfiniteQuery({
    queryKey: HISTORY_KEY,
    enabled: wanted,
    initialPageParam: FIRST_PAGE,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET("/scheduled-sends/history", {
          signal,
          params: {
            query: {
              limit: HISTORY_PAGE_SIZE,
              cursor: pageParam ?? undefined,
            },
          },
        }),
        t,
      ),
    getNextPageParam: (last) => last.page.next_cursor ?? null,
    // A message can close with no write here, so each opening reads again.
    staleTime: 0,
    refetchOnWindowFocus: "always",
  });
  // The query forgets that an error came from Load more once it reads again.
  const [nextPageError, setNextPageError] = useState<Error | null>(null);
  const { error, isFetching, isFetchNextPageError } = query;
  if (isFetchNextPageError && !isFetching && error !== nextPageError) {
    setNextPageError(error);
  }
  return {
    query,
    sends: query.data?.pages.flatMap((page) => page.data) ?? [],
    refreshFailed: query.isError && error !== nextPageError,
  };
}

/** A message that left the open list has closed, so a History on screen misses it. */
export function useHistoryFollowsList(
  open: readonly ScheduledSend[] | undefined,
  historyShown: boolean,
  historyReading: boolean,
) {
  const client = useQueryClient();
  const before = useRef(open);
  const missed = useRef(false);
  useEffect(() => {
    const ids = new Set(open?.map(({ id }) => id));
    const left = open && before.current?.some(({ id }) => !ids.has(id));
    before.current = open;
    missed.current = historyShown && (missed.current || left === true);
    // A read started now would cancel the one running, a pressed Load more too.
    if (missed.current && !historyReading) {
      missed.current = false;
      void client.invalidateQueries({ queryKey: HISTORY_KEY });
    }
  }, [client, open, historyShown, historyReading]);
}

export type ScheduledHistory = ReturnType<typeof useScheduledHistory>;

/** The entry a sent copy came from, whatever its status, or undefined for none. */
export function useScheduledEntryOf(activityId: string | undefined) {
  const t = useT();
  const { data } = useQuery({
    queryKey: [...SCHEDULED_SENDS_KEY, "of-activity", activityId],
    queryFn: async () =>
      unwrap(
        await api.GET("/scheduled-sends", {
          params: { query: { activity_id: activityId } },
        }),
        t,
      ),
    enabled: activityId !== undefined,
    // Only a delivery still trying changes while the reader looks at it.
    refetchInterval: ({ state }) =>
      entryOf(state.data, activityId)?.status === "released" && QUEUE_FRESH_MS,
  });
  return entryOf(data, activityId);
}

function entryOf(
  sends: readonly ScheduledSend[] | undefined,
  activityId: string | undefined,
): ScheduledSend | undefined {
  // A mail must still open when the answer is not a list.
  return Array.isArray(sends)
    ? sends.find((send) => send.activity_id === activityId)
    : undefined;
}

/**
 * One message as it stands now, files resolved, for an edit to start from.
 *
 * Dropped from the cache once nobody reads it, so each opening asks again.
 */
export function useScheduledSend(id: string | undefined) {
  const t = useT();
  return useQuery({
    queryKey: [...SCHEDULED_SENDS_KEY, id],
    queryFn: async () => {
      return unwrap(
        await api.GET("/scheduled-sends/{id}", {
          params: { path: { id: id ?? "" } },
        }),
        t,
      );
    },
    enabled: id !== undefined,
    gcTime: 0,
  });
}

/** The three tabs the queue page draws; every row belongs to one. */
export type QueueTab = "upcoming" | "attention" | "history";

/**
 * Which tab a message belongs to.
 *
 * Upcoming is work still going out: waiting messages and those handed to
 * delivery that the provider has not answered. Needs attention waits on the
 * sender: held messages and deliveries that gave up. History is closed: sent,
 * deleted or stopped. A message sent anyway was never given a time, so once
 * released it is listed only if its delivery gave up.
 */
export function tabOf(send: ScheduledSend): QueueTab | undefined {
  if (
    send.timed === false &&
    send.status !== "held" &&
    send.delivery_status !== "parked"
  ) {
    return undefined;
  }
  if (
    send.delivery_status === "privacy_stopped" ||
    send.delivery_status === "sent_by_hand"
  ) {
    return "history";
  }
  switch (send.status) {
    case "scheduled":
      return "upcoming";
    case "held":
      return "attention";
    case "released":
      return send.delivery_status === "parked" ? "attention" : "upcoming";
    default:
      return "history";
  }
}

/** The queue cut into its tabs, in the order the server sent it. */
export function partitionQueue(sends: readonly ScheduledSend[]) {
  const cut: Record<QueueTab, ScheduledSend[]> = {
    upcoming: [],
    attention: [],
    history: [],
  };
  for (const send of sends) {
    const tab = tabOf(send);
    if (tab) cut[tab].push(send);
  }
  return cut;
}
