// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type QueryKey,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { api } from "../../api/client";
import { ErrorLine } from "../../design-system/errorline";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural } from "../../i18n";
import { unwrap } from "../../lib/problem";
import { CONNECTION_WRITE_KEY } from "./connectors.channelrows";

/** Retry failed events for one connection of a list that shows several, and
 *  read that list again once they are queued. */
export function useRetryEvents(listKey: QueryKey) {
  const qc = useQueryClient();
  return useMutation({
    mutationKey: [...CONNECTION_WRITE_KEY, "retry"],
    mutationFn: async (id: string) =>
      unwrap(
        await api.POST("/channel-connections/{id}/retry", {
          params: { path: { id } },
        }),
      ),
    onSuccess: () => qc.invalidateQueries({ queryKey: listKey }),
  });
}

/** The last retry's result or error, drawn in the row of the account it was
 *  for, so a panel with several accounts never leaves it unnamed. */
export function RetryEventsOutcome({
  retry,
  account,
}: Readonly<{ retry: ReturnType<typeof useRetryEvents>; account: string }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  if (retry.variables !== account) return null;
  if (retry.isError) return <ErrorLine error={retry.error} />;
  if (!retry.data) return null;
  return (
    <p className="t-caption" role="status">
      {plural("connectors.business.retryResult", retry.data.retried, {
        count: formatNumber(retry.data.retried, locale),
      })}
    </p>
  );
}
