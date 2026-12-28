// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { type Translator, useT } from "../../i18n";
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

/**
 * The caller's own queue.
 *
 * No status filter on the request. One unfiltered read fills every group the
 * page shows, where asking per group would be three requests for one question.
 */
export function useScheduledSends() {
  const t = useT();
  return useQuery({
    queryKey: ["scheduled-sends"],
    queryFn: async () => {
      return unwrap(await api.GET("/scheduled-sends", {}), t);
    },
    staleTime: 60_000,
    // A message can be held while the rep is on another page.
    refetchInterval: 60_000,
  });
}

/**
 * One message as it stands now, files resolved, for an edit to start from.
 *
 * Dropped from the cache once nobody reads it, so each opening asks again.
 */
export function useScheduledSend(id: string | undefined) {
  const t = useT();
  return useQuery({
    queryKey: ["scheduled-sends", id],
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
 * sender: held messages and deliveries that gave up. History is closed: sent
 * and deleted. A message sent anyway was never given a time, so once released
 * it is listed only if its delivery gave up.
 */
export function tabOf(send: ScheduledSend): QueueTab | undefined {
  if (
    send.timed === false &&
    send.status !== "held" &&
    send.delivery_status !== "parked"
  ) {
    return undefined;
  }
  if (send.delivery_status === "privacy_stopped") return "history";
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

/**
 * How many rows each tab lists, from the same cut the tabs draw, so a figure
 * can never describe rows the tab does not show.
 */
export function queueCounts(
  sends: readonly ScheduledSend[],
): Record<QueueTab, number> {
  const cut = partitionQueue(sends);
  return {
    upcoming: cut.upcoming.length,
    attention: cut.attention.length,
    history: cut.history.length,
  };
}
