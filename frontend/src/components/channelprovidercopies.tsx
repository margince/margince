// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { Callout } from "../design-system/callout";
import { providerBrandName } from "../design-system/provider-mark";
import { formatNumber } from "../format/format";
import { useLocale, usePlural, useT } from "../i18n";

type Copies = components["schemas"]["ChannelProviderCopies"];
type Provider = components["schemas"]["ChannelEndedSync"]["provider"];

export function hasChannelCopyDetails(copies: Copies) {
  return Object.values(copies).some((count) => count > 0);
}

export function ChannelProviderCopies({
  copies,
}: Readonly<{ copies: Copies }>) {
  return (
    <>
      <ChannelCopyDetails copies={copies} />
      <ChannelCopyWarning copies={copies} />
    </>
  );
}

export function ChannelCopyDetails({ copies }: Readonly<{ copies: Copies }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  return (
    <>
      {copies.retained_messages > 0 && (
        <p>
          {plural("channelEnded.retained", copies.retained_messages, {
            count: formatNumber(copies.retained_messages, locale),
          })}
        </p>
      )}
      {copies.confirmed_redactions > 0 && (
        <>
          <p>
            {plural("channelEnded.redacted", copies.confirmed_redactions, {
              count: formatNumber(copies.confirmed_redactions, locale),
            })}
          </p>
          <p>{t("channelEnded.otherCopies")}</p>
        </>
      )}
    </>
  );
}

export function ChannelCopyWarning({
  copies,
  previousProvider,
}: Readonly<{ copies: Copies; previousProvider?: Provider }>) {
  const t = useT();
  if (
    copies.unverified_withdrawals === 0 &&
    copies.unconfirmed_deliveries === 0
  )
    return null;
  return (
    <Callout
      tone="warning"
      title={
        previousProvider
          ? t("channelEnded.checkPreviousPosts", {
              provider: providerBrandName(previousProvider) ?? previousProvider,
            })
          : t("channelEnded.checkPosts")
      }
    >
      {copies.unverified_withdrawals > 0 && (
        <p>{t("channelEnded.checkRemovals")}</p>
      )}
      {copies.unconfirmed_deliveries > 0 && (
        <p>{t("channelEnded.checkDeliveries")}</p>
      )}
    </Callout>
  );
}
