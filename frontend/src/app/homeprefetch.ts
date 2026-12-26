// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type QueryClient,
  QueryObserver,
  useQueryClient,
} from "@tanstack/react-query";
import { useEffect } from "react";
import { addressFrom } from "../features/brief/brief.view";
import { type AccessSnapshot, grants } from "../lib/accessgrants";
import { healthScope } from "../lib/healthscopekey";
import { homeDealsOptions } from "../lib/homedeals";
import { currentParams, type UrlParams, useUrlParams } from "../lib/urlstate";

// Fails closed while the session probe is out: the read needs `deal.read`.
export function mayReadHomeDeals(me: AccessSnapshot): boolean {
  return me !== undefined && grants(me, "deal", "read");
}

const opensMorning = (params: UrlParams) =>
  addressFrom(params).view === "morning";

// The temporary observer lets the route cancel an unfinished read.
// Release it on settlement so it cannot keep polling on another screen.
export function prefetchHome(
  client: QueryClient,
  params: UrlParams,
  seat: string,
): () => void {
  if (!opensMorning(params)) {
    return () => undefined;
  }
  const deals = homeDealsOptions(seat);
  const release = new QueryObserver(client, {
    ...deals,
    refetchInterval: false,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  }).subscribe(() => undefined);
  void client.prefetchQuery(deals).then(release);
  return release;
}

/** Starts Home's read for the shell, on the grant. */
export function useHomePrefetch(opensHome: boolean, me: AccessSnapshot): void {
  const client = useQueryClient();
  const [params] = useUrlParams();
  const readsDeals = opensHome && opensMorning(params) && mayReadHomeDeals(me);
  const seat = healthScope(me);
  useEffect(() => {
    if (!readsDeals || seat === undefined) {
      return;
    }
    return prefetchHome(client, currentParams(), seat);
  }, [client, readsDeals, seat]);
}
