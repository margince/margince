// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type QueryClient,
  type QueryKey,
  useQueryClient,
} from "@tanstack/react-query";
import { useEffect, useMemo, useRef } from "react";
import { REQUEST_TIMEOUT_MS } from "../../api/client";
import type { components } from "../../api/schema";
import { recordWriteKeys } from "../../lib/recordwritekeys";
import { factsKey } from "./companyfacts.query";
import { profileFieldsKey, settleClaims } from "./evidenceverdict";

type Company = components["schemas"]["Company"];
type SiteReadReport = components["schemas"]["SiteReadReport"];

/**
 * When a read ended, by this browser's clock. The server's clock may differ, so
 * its time is moved by the difference its own answer shows. The rest rounds to
 * later, which asks once too often and never too seldom.
 */
export function endedHere(
  report: SiteReadReport,
  answeredAt: string | null,
): number {
  const ended = Date.parse(report.finished_at ?? report.created_at);
  const server = Date.parse(answeredAt ?? "");
  return Number.isNaN(server) ? ended : ended + Date.now() - server;
}

/**
 * Asks again for everything a website read writes once that read has ended. For
 * a read that ended before the page opened, that is only what may be older.
 */
export function useRefreshAfterSiteRead(
  company: Company,
  report: (SiteReadReport & Readonly<{ endedHere: number }>) | null | undefined,
): void {
  const queryClient = useQueryClient();
  const { id, is_anchor = false } = company;
  const opened = useMemo(() => openingOf(queryClient, id), [id, queryClient]);
  const visit = useRef<{ opened: Opening; settled?: string }>(null);
  const answered = report !== undefined;
  // With its time: a read that failed can be tried again and end once more.
  const ended =
    report && hasEnded(report)
      ? `${report.read_id} ${report.finished_at}`
      : undefined;
  const endedAt = report?.endedHere ?? 0;
  useEffect(() => {
    if (!answered) {
      return;
    }
    const firstAnswer = visit.current?.opened !== opened;
    if (firstAnswer) {
      visit.current = { opened };
    }
    if (!ended || !visit.current || visit.current.settled === ended) {
      return;
    }
    visit.current.settled = ended;
    if (firstAnswer && endedAt < opened.at) {
      void refreshOlder(queryClient, opened, endedAt);
    } else {
      void refreshAll(queryClient, { id, is_anchor });
    }
  }, [answered, ended, endedAt, opened, id, is_anchor, queryClient]);
}

function hasEnded({ status }: SiteReadReport): boolean {
  return status !== "queued" && status !== "deferred" && status !== "running";
}

type HeldRead = Readonly<{
  queryKey: QueryKey;
  // The answer is not older than this.
  asOf: number;
  dataUpdatedAt: number;
  asking: boolean;
}>;
type Opening = Readonly<{ at: number; reads: readonly HeldRead[] }>;

const readKeys = (companyId: string): readonly QueryKey[] => [
  factsKey(companyId),
  profileFieldsKey(companyId),
  ...recordWriteKeys("company", companyId),
];

// The answers on hand as the page opens, and the ones already asked for. A read
// that is neither is asked for by this visit.
function openingOf(queryClient: QueryClient, companyId: string): Opening {
  const at = Date.now();
  const reads = readKeys(companyId)
    .flatMap((queryKey) => queryClient.getQueryCache().findAll({ queryKey }))
    .map(({ queryKey, state }) => ({
      queryKey,
      // Nothing says when a first request left, only that it has not timed out.
      asOf: state.dataUpdatedAt || at - REQUEST_TIMEOUT_MS,
      dataUpdatedAt: state.dataUpdatedAt,
      asking: state.fetchStatus !== "idle",
    }))
    .filter((read) => read.dataUpdatedAt > 0 || read.asking);
  return { at, reads };
}

async function refreshOlder(
  queryClient: QueryClient,
  { reads }: Opening,
  endedAt: number,
) {
  const older = reads
    .filter((read) => read.asOf < endedAt && !askedSince(queryClient, read))
    .map((read) => read.queryKey);
  await dropFirstRequests(queryClient, older);
  await Promise.all(
    older.map((queryKey) =>
      queryClient.invalidateQueries({ queryKey, exact: true }),
    ),
  );
}

// A request already out at the opening may have left before the read ended.
function askedSince(queryClient: QueryClient, read: HeldRead): boolean {
  const now = queryClient.getQueryState(read.queryKey);
  return (
    !read.asking &&
    (now?.fetchStatus !== "idle" || now.dataUpdatedAt > read.dataUpdatedAt)
  );
}

async function refreshAll(
  queryClient: QueryClient,
  company: Readonly<{ id: string; is_anchor: boolean }>,
) {
  await dropFirstRequests(queryClient, readKeys(company.id));
  await settleClaims(queryClient, company);
}

// An invalidation leaves a first request in flight alone, and its answer may
// predate the end of the read.
async function dropFirstRequests(
  queryClient: QueryClient,
  queryKeys: readonly QueryKey[],
) {
  await Promise.all(
    queryKeys.map((queryKey) =>
      queryClient.cancelQueries({
        queryKey,
        predicate: ({ state }) => state.data === undefined,
      }),
    ),
  );
}
