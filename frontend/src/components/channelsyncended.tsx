// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { Callout } from "../design-system/callout";
import { Disclosure } from "../design-system/disclosure";
import { formatDateTime } from "../format/format";
import { useLocale, useT } from "../i18n";
import { useViewerZone } from "../lib/viewerzone";

import {
  ChannelCopyDetails,
  ChannelCopyWarning,
} from "./channelprovidercopies";

type Ended = components["schemas"]["ChannelEndedSync"];

export function ChannelSyncEnded({
  sync,
  canEdit,
}: Readonly<{ sync: Ended; canEdit: boolean }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  return (
    <>
      <Callout tone="info" title={t("channelEnded.title")}>
        {t("channelEnded.retention")}
      </Callout>
      {canEdit && <ChannelCopyWarning copies={sync} />}
      <Disclosure summary={t("channelLink.syncDetails")}>
        <p>
          {t("channelEnded.endedAt", {
            at: formatDateTime(sync.ended_at, locale, zone),
          })}
        </p>
        <p>
          {sync.read_through
            ? t("channelEnded.read", {
                at: formatDateTime(sync.read_through, locale, zone),
              })
            : t("channelEnded.noRead")}
        </p>
        {sync.last_posted_at && (
          <p>
            {t("channelEnded.posted", {
              at: formatDateTime(sync.last_posted_at, locale, zone),
            })}
          </p>
        )}
        {canEdit && <ChannelCopyDetails copies={sync} />}
      </Disclosure>
    </>
  );
}
