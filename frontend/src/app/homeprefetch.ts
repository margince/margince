// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type QueryClient,
  type QueryKey,
  useQueryClient,
} from "@tanstack/react-query";
import { useEffect } from "react";
import { addressFrom } from "../features/brief/brief.view";
import { type AccessSnapshot, grants } from "../lib/accessgrants";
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
// known: the server refuses it to a reader without `deal.read`, and a failed
// prefetch would leave an error in the cache for the screen to show. The read
// uses the hook's own options, so the screen joins a request in flight. An
// answer already back is noted, so the screen's mount does not fetch it again
// (liveOnMount in queryclient.ts).
export function prefetchHome(client: QueryClient, params: UrlParams): void {
  if (!opensMorning(params)) {
    return;
  }
  const deals = homeDealsOptions();
  prefetched(client, deals.queryKey, () => client.prefetchQuery(deals));
}

/** Starts Home's read for the shell, on the grant. */
export function useHomePrefetch(opensHome: boolean, me: AccessSnapshot): void {
  const client = useQueryClient();
  const readsDeals = mayReadHomeDeals(me);
  useEffect(() => {
    if (opensHome && readsDeals) {
      prefetchHome(client, currentParams());
    }
  }, [opensHome, client, readsDeals]);
}
