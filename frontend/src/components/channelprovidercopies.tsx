// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { Callout } from "../design-system/callout";
import { providerBrandName } from "../design-system/provider-mark";
import { formatNumber } from "../format/format";
import { useLocale, useT } from "../i18n";

type Copies = components["schemas"]["ChannelProviderCopies"];
type Provider = components["schemas"]["ChannelEndedSync"]["provider"];

export function ChannelProviderCopies({
  copies,
}: Readonly<{ copies: Copies }>) {
  const t = useT();
  const { locale } = useLocale();
  return (
    <>
      <p>
        {t("channelEnded.copies", {
          retained: formatNumber(copies.retained_messages, locale),
          redacted: formatNumber(copies.confirmed_redactions, locale),
        })}
      </p>
      <ChannelCopyWarning copies={copies} />
    </>
  );
}

export function ChannelCopyWarning({
  copies,
  previousProvider,
}: Readonly<{ copies: Copies; previousProvider?: Provider }>) {
  const t = useT();
  const { locale } = useLocale();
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
      {t("channelEnded.action", {
        withdrawals: formatNumber(copies.unverified_withdrawals, locale),
        unknown: formatNumber(copies.unconfirmed_deliveries, locale),
      })}
    </Callout>
  );
}
