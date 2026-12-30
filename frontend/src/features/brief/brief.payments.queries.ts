// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  focusManager,
  type InfiniteData,
  type QueryClient,
  useInfiniteQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useEffect } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { grants } from "../../lib/accessgrants";
import { healthScope } from "../../lib/healthscopekey";
import { problemFieldErrorsOf, unwrap } from "../../lib/problem";
import { useMe, useSessionDoubt } from "../../lib/session";

/** How long the tab must be hidden before the payments are read again. */
export const PAYMENTS_AWAY_MS = 5 * 60_000;

const paymentsKey = (scope: string | undefined) => ["customer-payments", scope];

type PaymentPages = InfiniteData<
  components["schemas"]["CustomerPayments"],
  string
>;

// The newest page stays until the first one arrives. Emptied data would unmount
// the card, and with it a drawer the reader has open.
function readFromFirstPage(client: QueryClient, scope: string | undefined) {
  const queryKey = paymentsKey(scope);
  client.setQueryData<PaymentPages>(queryKey, (data) => {
    const newest = data?.pages.at(-1);
    return newest && { pages: [newest], pageParams: [""] };
  });
  void client.refetchQueries({ queryKey, exact: true });
}

export function useCustomerPayments(enabled: boolean) {
  const client = useQueryClient();
  const me = useMe();
  const { doubted } = useSessionDoubt();
  const scope = healthScope(me.data);
  const allowed =
    me.isSuccess &&
    !doubted &&
    grants(me.data, "finance", "read") &&
    grants(me.data, "company", "read");
  const query = useInfiniteQuery({
    queryKey: paymentsKey(scope),
    enabled: enabled && allowed && scope !== undefined,
    staleTime: 0,
    refetchOnWindowFocus: false,
    gcTime: 0,
    initialPageParam: "",
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET("/finance/customer-payments", {
          params: { query: { cursor: pageParam || undefined, limit: 50 } },
          signal,
        }),
      ),
    getNextPageParam: (last) =>
      last.page.has_more ? (last.page.next_cursor ?? undefined) : undefined,
  });
  // The payments are read again only when the reader comes back from a tab
  // hidden for longer than PAYMENTS_AWAY_MS. A quick switch keeps the list.
  useEffect(() => {
    let hiddenAt: number | undefined;
    return focusManager.subscribe((focused) => {
      if (!focused) {
        hiddenAt = Date.now();
        return;
      }
      const away = hiddenAt === undefined ? 0 : Date.now() - hiddenAt;
      hiddenAt = undefined;
      if (
        away > PAYMENTS_AWAY_MS &&
        enabled &&
        allowed &&
        scope !== undefined
      ) {
        readFromFirstPage(client, scope);
      }
    });
  }, [client, enabled, allowed, scope]);
  const pages = query.data?.pages;
  const latest = pages?.at(-1);
  // A cursor from a previous source or invoice order cannot be retried.
  const staleCursor =
    query.isFetchNextPageError &&
    problemFieldErrorsOf(query.error).some(
      (fault) =>
        fault.field === "cursor" && fault.code === "cursor_param_mismatch",
    );
  useEffect(() => {
    if (
      staleCursor ||
      (latest &&
        pages?.some((page) => page.access_scope !== latest.access_scope))
    ) {
      readFromFirstPage(client, scope);
    }
  }, [staleCursor, latest, pages, client, scope]);
  return {
    query,
    allowed,
    latest,
    pages:
      pages?.filter((page) => page.access_scope === latest?.access_scope) ?? [],
  };
}
