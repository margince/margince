// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Home's one read: the reader's deals as finished rows, the other work, today's
// meetings, the header values and the counts. The key sits under the Worklist's
// own prefix, so a disposition write that stales the Worklist stales Home too.

import { queryOptions, useQuery } from "@tanstack/react-query";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { unwrap } from "./problem";
import { useMe } from "./session";
import { HOME_DAY_FRESH_MS, worklistKey } from "./workkeys";

export type HomeDeals = components["schemas"]["HomeDeals"];
export type HomeDealRow = components["schemas"]["HomeDealRow"];
export type HomeDealState = HomeDealRow["state"];
export type HomeSectionState = components["schemas"]["HomeSectionState"];
type WorklistItem = components["schemas"]["WorklistItem"];

// Every Home read, whatever seat it was made for.
export const homeDealsKey = [...worklistKey, "home", "deals"] as const;

/**
 * The key of one seat's Home. The user id is part of the key. A render that
 * follows a session change in another tab can never read the previous seat's
 * answer. It finds an empty key until its own read comes back.
 */
export const homeDealsKeyFor = (seat: string) =>
  [...homeDealsKey, seat] as const;

export function isHomeDealsKey(key: readonly unknown[]): boolean {
  return homeDealsKey.every((part, at) => key[at] === part);
}

// The longest a timer may wait; a browser fires one past 2^31 ms at once.
const LONGEST_WAIT_MS = 60 * 60_000;
// An unassigned lead on screen can be taken by a colleague, so Home reads again
// within this long to drop it from the seats that did not take it.
const UNASSIGNED_RECHECK_MS = 60_000;
// A row that comes due moves to Act now once the server reads it again. The
// next read waits for the next due time, plus a little for the clock.
const DUE_SLACK_MS = 2_000;

/** How long until a row of the answer comes due, or the freshness window. */
export function untilNextHomeDue(
  data: HomeDeals | undefined,
  now: number,
): number {
  let next = Number.POSITIVE_INFINITY;
  const due: (string | null | undefined)[] = [
    ...(data?.deals ?? []).map((row) => row.due?.at),
    ...(data?.other_work ?? []).map((item: WorklistItem) => item.due_at),
    ...(data?.leads.rows ?? []).flatMap((lead) => [
      lead.reply?.deadline_at,
      lead.next_attempt?.at,
    ]),
  ];
  for (const at of due) {
    const time = at ? Date.parse(at) : Number.NaN;
    if (time > now && time < next) next = time;
  }
  const pool = data?.leads.rows.some((lead) => lead.unassigned);
  return Math.min(
    Number.isFinite(next) ? next - now + DUE_SLACK_MS : HOME_DAY_FRESH_MS,
    HOME_DAY_FRESH_MS,
    LONGEST_WAIT_MS,
    pool ? UNASSIGNED_RECHECK_MS : LONGEST_WAIT_MS,
  );
}

export function homeDealsOptions(seat: string) {
  return queryOptions({
    queryKey: homeDealsKeyFor(seat),
    queryFn: async ({ signal }) =>
      unwrap(await api.GET("/home/deals", { signal })),
    staleTime: HOME_DAY_FRESH_MS,
    refetchOnWindowFocus: true,
    refetchInterval: (query) => untilNextHomeDue(query.state.data, Date.now()),
  });
}

export function useHomeDeals() {
  const seat = useMe().data?.user?.id;
  return useQuery({
    ...homeDealsOptions(seat ?? ""),
    enabled: seat !== undefined,
  });
}
