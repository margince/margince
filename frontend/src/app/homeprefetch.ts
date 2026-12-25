// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type QueryClient,
  type QueryKey,
  QueryObserver,
  useQueryClient,
} from "@tanstack/react-query";
import { useEffect } from "react";
import { addressFrom } from "../features/brief/brief.view";
import { type AccessSnapshot, grants } from "../lib/accessgrants";
import { healthScope } from "../lib/healthscopekey";
import { homeDealsOptions } from "../lib/homedeals";
import { currentParams, type UrlParams } from "../lib/urlstate";
import { notePrefetched } from "./queryclient";

// Fails closed while the session probe is out: the read needs `deal.read`.
export function mayReadHomeDeals(me: AccessSnapshot): boolean {
  return me !== undefined && grants(me, "deal", "read");
}

// Noted only when the call fetched. A prefetch also resolves on a fresh cache
// hit, and that answer is not one this load fetched.
function prefetched(
  client: QueryClient,
  queryKey: QueryKey,
  fetch: () => Promise<void>,
): void {
  const find = () => client.getQueryCache().find({ queryKey, exact: true });
  const before = find()?.state.dataUpdateCount ?? 0;
  void fetch().then(() => {
    const query = find();
    if (query && query.state.dataUpdateCount > before) {
      notePrefetched(query.queryHash, query.state.dataUpdatedAt);
    }
  });
}

const opensMorning = (params: UrlParams) =>
  addressFrom(params).view === "morning";

// Home's one read, started with the session probe (App.tsx) once the grant is
// known. The server refuses it to a reader without `deal.read`, and a failed
// prefetch would leave an error in the cache for the screen to show. The read
// uses the hook's own options, so the screen joins a request in flight. An
// answer already back is noted (liveOnMount in queryclient.ts), so the
// screen's mount does not fetch it again.
//
// The returned cleanup belongs to the route. A prefetch has no observer, so a
// reader who leaves first would leave the read assembling. One is held while
// the read is in flight, so React Query can abort it; after, it would count as
// a screen showing Home.
//
// The read is keyed by the seat it was made for. A session change in another
// tab leaves this answer under a key the next seat never reads.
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
  prefetched(client, deals.queryKey, () =>
    client.prefetchQuery(deals).then(release),
  );
  return release;
}

/** Starts Home's read for the shell, on the grant. */
export function useHomePrefetch(opensHome: boolean, me: AccessSnapshot): void {
  const client = useQueryClient();
  const readsDeals = mayReadHomeDeals(me);
  const seat = healthScope(me);
  useEffect(() => {
    if (!opensHome || !readsDeals || seat === undefined) {
      return;
    }
    return prefetchHome(client, currentParams(), seat);
  }, [opensHome, client, readsDeals, seat]);
}
