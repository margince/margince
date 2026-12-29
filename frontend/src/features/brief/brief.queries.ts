// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  queryOptions,
  type UseQueryResult,
  useQuery,
} from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { throwProblem, unwrap } from "../../lib/problem";
import { briefKey } from "../../lib/workkeys";

// Brief's reads, in one place. The screen fans out to five of them and each is
// gated on its own, deliberately: a transient failure in the decisions queue
// must never hide a healthy brief, and one combined "my day" payload does not
// exist on the server.

export type MorningBrief = components["schemas"]["MorningBrief"];
export type WeeklyReview = components["schemas"]["WeeklyReview"];
export type MorningBriefItem = components["schemas"]["MorningBriefItem"];
export type Deal = components["schemas"]["Deal"];

// `enabled` is false for a reader without `deal.read`, which the run needs.
export function useMorningBrief(
  enabled = true,
): UseQueryResult<MorningBrief | null> {
  return useQuery({
    ...morningBriefOptions,
    enabled,
    select: (run) => (enabled ? run : null),
  });
}

/** The read useMorningBrief makes, which Home's prefetch also starts. */
export const morningBriefOptions = queryOptions({
  queryKey: briefKey,
  // On the same schedule as the attention feed. The Worklist's briefing lane
  // is both: the feed says which entries still wait, and this says what each
  // one is. Refreshed apart, a fresh list of ids meets a stale set of items.
  // An empty intersection then draws the quiet-morning plate over real work.
  queryFn: async (): Promise<MorningBrief | null> => {
    const { data, error, response } = await api.GET("/brief");
    // No run yet is not a failure: it is a page that offers to make one.
    if (response.status === 204) {
      return null;
    }
    if (error) {
      throwProblem(error);
    }
    return data ?? null;
  },
});

/**
 * The rep's weekly retrospective — the most recent, or a named week.
 *
 * `204` is not a failure. A rep whose first Monday has not come round yet has
 * no review, and the page says so rather than showing an error.
 * `enabled` is false where nothing on screen reads the review, as on Today.
 */
export function useWeeklyReview(
  week?: string,
  enabled = true,
): UseQueryResult<WeeklyReview | null> {
  return useQuery({
    queryKey: ["weekly-review", week ?? "latest"],
    enabled,
    queryFn: async (): Promise<WeeklyReview | null> => {
      const { data, error, response } = await api.GET(
        "/weekly-reviews/latest",
        {
          params: { query: week === undefined ? {} : { week } },
        },
      );
      if (response.status === 204) {
        return null;
      }
      if (error) {
        throwProblem(error);
      }
      // A payload that is not a review reads as no review, not as one with
      // undefined fields. The panel formats local_week_start straight away, so
      // a half-shaped answer would take Brief's whole render down rather than
      // drawing the honest "no review yet" state.
      return data?.local_week_start === undefined ? null : data;
    },
  });
}

/** The weeks this rep has a review for — the archive's index. */
type WeeklyIndex = components["schemas"]["WeeklyReviewIndex"];
export type WeekEntry = components["schemas"]["WeeklyReviewIndexEntry"];

// One read of the archive's index; each hook below selects its own slice.
function useWeeklyIndex<T>(
  select: (index: WeeklyIndex) => T,
): UseQueryResult<T> {
  return useQuery({
    queryKey: ["weekly-review-index"],
    queryFn: async (): Promise<WeeklyIndex> => {
      const data = unwrap(await api.GET("/weekly-reviews"));
      // Never undefined out of this hook. React Query refuses an undefined
      // result, and a payload without the field is a server that answered
      // something else — which must read as "no weeks", not as a crash that
      // takes Brief's whole render with it.
      return { weeks: data?.weeks ?? [], entries: data?.entries };
    },
    select,
  });
}

/** The weeks with a report, newest first. */
export function useWeeklyReviewIndex(): UseQueryResult<readonly string[]> {
  return useWeeklyIndex((index) => index.weeks);
}

/** The same weeks with what each won; empty from a server that sends none. */
export function useWeeklyWins(): UseQueryResult<readonly WeekEntry[]> {
  return useWeeklyIndex((index) => index.entries ?? []);
}
