// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Home's "Done for you": the changes Margince made to the reader's deals with
// their receipts, even after a deal leaves the open list. One read replaces the
// handled receipts, the pending deal changes and the done lane.

import { queryOptions, useQuery } from "@tanstack/react-query";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { unwrap } from "./problem";
import { useMe } from "./session";
import { HOME_DAY_FRESH_MS, worklistKey } from "./workkeys";

export type HomeDone = components["schemas"]["HomeDone"];
export type HomeDoneDeal = components["schemas"]["HomeDoneDeal"];

/** Under the Worklist prefix, so an Undo that stales the Worklist stales this. */
export const homeDoneKey = [...worklistKey, "home", "done"] as const;

export function homeDoneOptions(seat: string) {
  return queryOptions({
    queryKey: [...homeDoneKey, seat] as const,
    queryFn: async ({ signal }) =>
      unwrap(await api.GET("/home/done", { signal })),
    staleTime: HOME_DAY_FRESH_MS,
    // Read again on the cadence of Home's own read, while Home is mounted and
    // the tab is visible.
    refetchInterval: HOME_DAY_FRESH_MS,
    refetchOnWindowFocus: true,
  });
}

export function useHomeDone(enabled = true) {
  const seat = useMe().data?.user?.id;
  return useQuery({
    ...homeDoneOptions(seat ?? ""),
    enabled: enabled && seat !== undefined,
  });
}
