// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Home's "Done for you": the changes Margince made to the reader's deals with
// their receipts, and every other change as one count. One read replaces the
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
  });
}

export function useHomeDone() {
  const seat = useMe().data?.user?.id;
  return useQuery({
    ...homeDoneOptions(seat ?? ""),
    enabled: seat !== undefined,
  });
}
