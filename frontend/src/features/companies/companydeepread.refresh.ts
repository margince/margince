// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type QueryClient,
  type QueryState,
  useQueryClient,
} from "@tanstack/react-query";
import { useEffect, useMemo, useRef } from "react";
import type { components } from "../../api/schema";
import { recordWriteKeys } from "../../lib/recordwritekeys";
import { factsKey } from "./companyfacts.query";
import { profileFieldsKey, settleClaims } from "./evidenceverdict";

type Company = components["schemas"]["Company"];
type SiteReadReport = components["schemas"]["SiteReadReport"];

/**
 * Asks again for everything a website read writes once that read has ended. On
 * the first answer only what is older than the read is asked for again.
 */
export function useRefreshAfterSiteRead(
  company: Company,
  report: SiteReadReport | null | undefined,
): void {
  const queryClient = useQueryClient();
  const { id, is_anchor = false } = company;
  const opened = useMemo(() => heldReads(queryClient, id), [id, queryClient]);
  const first = useRef<{ opened: typeof opened; ended?: string }>(null);
  const answered = report !== undefined;
  const ended = report && hasEnded(report) ? report.read_id : undefined;
  const endedAt = Date.parse(report?.finished_at ?? report?.created_at ?? "");
  useEffect(() => {
    if (!answered) {
      return;
    }
    if (first.current?.opened !== opened) {
      first.current = { opened, ended };
    }
    if (!ended) {
      return;
    }
    if (first.current.ended !== ended) {
      void settleClaims(queryClient, { id, is_anchor });
      return;
    }
    for (const read of opened) {
      const now = queryClient.getQueryState(read.queryKey);
      if (needsAskingAgain(read, now, endedAt)) {
        void queryClient.invalidateQueries({
          queryKey: read.queryKey,
          exact: true,
        });
      }
    }
  }, [answered, ended, endedAt, opened, id, is_anchor, queryClient]);
}

function hasEnded({ status }: SiteReadReport): boolean {
  return status !== "queued" && status !== "deferred" && status !== "running";
}

function needsAskingAgain(
  held: HeldRead,
  now: QueryState | undefined,
  endedAt: number,
): boolean {
  // A request already out at the opening may have left before the read ended.
  const askedHere =
    !held.asking &&
    (now?.fetchStatus !== "idle" || now.dataUpdatedAt > held.dataUpdatedAt);
  return held.dataUpdatedAt < endedAt && !askedHere;
}

type HeldRead = ReturnType<typeof heldReads>[number];

// The answers already on hand. A read with none yet is asked for by this visit.
function heldReads(queryClient: QueryClient, companyId: string) {
  return [
    factsKey(companyId),
    profileFieldsKey(companyId),
    ...recordWriteKeys("company", companyId),
  ].flatMap((queryKey) =>
    queryClient
      .getQueryCache()
      .findAll({ queryKey })
      .filter((query) => query.state.data !== undefined)
      .map((query) => ({
        queryKey: query.queryKey,
        dataUpdatedAt: query.state.dataUpdatedAt,
        asking: query.state.fetchStatus !== "idle",
      })),
  );
}
