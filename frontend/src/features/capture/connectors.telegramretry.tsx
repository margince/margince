// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import { ErrorLine } from "../../design-system/errorline";
import { PanelBody } from "../../design-system/panel";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural } from "../../i18n";
import { unwrap } from "../../lib/problem";

// Retrying a bot's failed events, and the line that reports how many went again.
export function useBotRetry() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (id: string) =>
      unwrap(
        await api.POST("/channel-connections/{id}/retry", {
          params: { path: { id } },
        }),
      ),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["channel-connections"] });
    },
  });
}

export function BotRetryOutcome({
  retry,
}: Readonly<{ retry: ReturnType<typeof useBotRetry> }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  if (retry.isError) {
    return (
      <PanelBody>
        <ErrorLine error={retry.error} />
      </PanelBody>
    );
  }
  if (!retry.data) return null;
  return (
    <PanelBody>
      {plural("connectors.business.retryResult", retry.data.retried, {
        count: formatNumber(retry.data.retried, locale),
      })}
    </PanelBody>
  );
}
