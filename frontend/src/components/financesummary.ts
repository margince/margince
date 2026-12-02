import { useQuery } from "@tanstack/react-query";
import { useRef } from "react";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { unwrap } from "../lib/problem";

/**
 * A sync the reader is waiting for. `syncedAt` is the `last_synced_at` the
 * summary read when it was queued, and `since` the clock time it was queued.
 * After `until` the card stops asking.
 */
export type SyncWait = Readonly<{
  syncedAt: string | null;
  since: number;
  until: number;
}>;

const SYNC_POLL_MS = 3_000;

// The account's finance summary, here because the KPI row reads it too: one
// query key keeps both readings in agreement for one request. With a `wait`, it
// reads again until the queued sync lands, fails, or the wait ends. A failure
// keeps `last_synced_at`, so the state ends it, but only after a healthy reading
// fetched in the wait: an error before one predates the link.
export function useFinanceSummary(
  companyId: string,
  enabled = true,
  wait?: SyncWait,
) {
  const healthyDuring = useRef<SyncWait>(undefined);
  return useQuery<components["schemas"]["CompanyFinanceSummary"]>({
    enabled,
    queryKey: ["finance-summary", companyId],
    refetchInterval: (query) => {
      const data = query.state.data;
      if (
        wait === undefined ||
        (data?.last_synced_at ?? null) !== wait.syncedAt ||
        Date.now() >= wait.until
      ) {
        return false;
      }
      // The reading cached before the link says nothing about the sync.
      if (query.state.dataUpdatedAt < wait.since) {
        return SYNC_POLL_MS;
      }
      if (data?.state !== "error") {
        healthyDuring.current = wait;
        return SYNC_POLL_MS;
      }
      return healthyDuring.current === wait ? false : SYNC_POLL_MS;
    },
    queryFn: async () => {
      return unwrap(
        await api.GET("/companies/{id}/finance-summary", {
          params: { path: { id: companyId } },
        }),
      );
    },
  });
}

type FinanceSummary = components["schemas"]["CompanyFinanceSummary"];

/**
 * The account's overdue money as every surface reads it: the company banner,
 * the payment health line and the Finance panel. One rule for when it shows.
 */
export type OverdueReading = Readonly<{
  amountMinor: number;
  currency: string;
  // Absent from an older server, which sends the amount alone.
  count?: number;
  oldestDays?: number;
  dunningLevel?: number;
  // Set when the figures are the last good sync's. The source is stale or its
  // last refresh failed, so an invoice may be paid since.
  asOf?: string;
}>;

// Null when nothing is overdue or the figure has no sync to vouch for it. A
// stale or failed source still shows, dated, because the last good answer is
// what we know.
export function overdueReadingOf(
  summary: FinanceSummary | undefined,
): OverdueReading | null {
  const overdue = summary?.overdue;
  if (
    !summary?.last_synced_at ||
    overdue?.amount_minor == null ||
    overdue.amount_minor <= 0 ||
    !overdue.currency
  ) {
    return null;
  }
  if (
    summary.state !== "connected" &&
    summary.state !== "stale" &&
    summary.state !== "error"
  ) {
    return null;
  }
  return {
    amountMinor: overdue.amount_minor,
    currency: overdue.currency,
    count: summary.overdue_count ?? undefined,
    oldestDays: summary.oldest_overdue_days ?? undefined,
    dunningLevel: summary.dunning_level ?? undefined,
    asOf: summary.state === "connected" ? undefined : summary.last_synced_at,
  };
}
