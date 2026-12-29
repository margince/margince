// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { Button } from "../design-system/atoms";
import { ErrorLine } from "../design-system/errorline";
import { providerName } from "../format/connectorprovider";
import { formatDateTime } from "../format/format";
import { useLocale, useT } from "../i18n";
import { SCHEDULED_SENDS_KEY, showsAMessage } from "../lib/activitykeys";
import { useOpenSource } from "../lib/opensource";
import { unwrap } from "../lib/problem";
import { useViewerZone } from "../lib/viewerzone";
import { worklistKey } from "../lib/workkeys";

type Delivery = components["schemas"]["EmailDelivery"];

export function HandSentDelivery({
  activityId,
  delivery,
}: Readonly<{ activityId: string; delivery?: Delivery | null }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const openSource = useOpenSource();
  const client = useQueryClient();
  const retry = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST("/activities/{id}/retry-hand-sent-delivery", {
          params: { path: { id: activityId } },
        }),
        t,
      ),
    onSuccess: async () => {
      await Promise.all([
        client.invalidateQueries({ predicate: showsAMessage }),
        client.invalidateQueries({ queryKey: worklistKey }),
        client.invalidateQueries({ queryKey: SCHEDULED_SENDS_KEY }),
      ]);
    },
  });
  if (delivery?.reason_code !== "sent_by_hand") return null;
  const captured = delivery.sent_by_hand_activity_id;
  return (
    <>
      <span className="t-caption">
        {delivery.sent_by_hand_at && delivery.sent_by_hand_provider
          ? t("email.sentByHandFrom", {
              provider: providerName(delivery.sent_by_hand_provider, t),
              when: formatDateTime(delivery.sent_by_hand_at, locale, zone),
            })
          : t("deliveryReason.sentByHand")}
      </span>
      {captured && openSource && (
        <Button variant="link" onClick={() => openSource(captured)}>
          {t("email.openHandSentCopy")}
        </Button>
      )}
      {delivery.can_retry_delivery && (
        <Button pending={retry.isPending} onClick={() => retry.mutate()}>
          {t("email.sendItAnyway")}
        </Button>
      )}
      {retry.error && <ErrorLine error={retry.error} />}
    </>
  );
}
