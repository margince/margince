// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import {
  messengerServiceInUse,
  useMessengerService,
} from "../../components/messenger/messenger.service";
import { Panel, PanelBody } from "../../design-system/panel";
import { ProviderList } from "../../design-system/providerrow";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useCanWrite, useGrantRefused } from "../../lib/capability";
import { ChannelInstallations } from "./channelinstallations";
import { MessagingServiceSwitch } from "./messagingserviceswitch";
import { OAuthProviderRow } from "./oauth-apps-card";

/** The company's team messaging service: the selector, then the shared setup
 *  of the service it selects. The Dispact bot rows belong to the capture
 *  feature, so the page passes them in. They offer Set up, with its note, only
 *  while Dispact is selected; a bot left from another choice stays removable. */
export function MessagingProvidersPanel({
  dispactBot,
}: Readonly<{ dispactBot: (setUpFacts?: MessageKey) => ReactNode }>) {
  const service = useMessengerService();
  const selected = messengerServiceInUse(service.data);
  return (
    <>
      <MessagingServiceSwitch>
        {dispactBot(
          selected === "dispact"
            ? "connectors.bot.dispactEmptyNote"
            : undefined,
        )}
      </MessagingServiceSwitch>
      {(selected === "slack" || selected === "teams") && (
        <SharedAppSetup provider={selected} />
      )}
    </>
  );
}

function SharedAppSetup({
  provider,
}: Readonly<{ provider: "slack" | "teams" }>) {
  const t = useT();
  const canManage = useCanWrite("capture_settings", "update");
  const readOnly = useGrantRefused({
    object: "capture_settings",
    action: "update",
  });
  return (
    <>
      <ChannelInstallations />
      <Panel title={t("messenger.apps")}>
        <PanelBody>
          {readOnly && <p>{t("oauthApp.noWriteReason")}</p>}
          <ProviderList>
            <OAuthProviderRow
              provider={provider === "teams" ? "microsoft" : "slack"}
              canManage={canManage}
            />
          </ProviderList>
        </PanelBody>
      </Panel>
    </>
  );
}
