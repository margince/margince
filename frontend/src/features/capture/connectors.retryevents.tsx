// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation } from "@tanstack/react-query";
import { api } from "../../api/client";
import { ErrorLine } from "../../design-system/errorline";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural } from "../../i18n";
import { unwrap } from "../../lib/problem";

/** Retry failed events for one account of a panel that lists several. */
export function useRetryEvents(onDone: () => void) {
  return useMutation({
    mutationFn: async (id: string) =>
      unwrap(
        await api.POST("/channel-connections/{id}/retry", {
          params: { path: { id } },
        }),
      ),
    onSuccess: onDone,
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
    <p>
      {plural("connectors.business.retryResult", retry.data.retried, {
        count: formatNumber(retry.data.retried, locale),
      })}
    </p>
  );
}
