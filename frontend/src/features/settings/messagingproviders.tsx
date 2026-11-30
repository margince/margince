// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId } from "react";
import { useMessengerService } from "../../components/messenger/messenger.service";
import { Panel, PanelBody } from "../../design-system/panel";
import { ProviderList } from "../../design-system/providerrow";
import { useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { ChannelInstallations } from "./channelinstallations";
import { MessagingServiceSwitch } from "./messagingserviceswitch";
import { OAuthProviderRow } from "./oauth-apps-card";

/** The company's team messaging service: the selector, then the shared setup
 *  of the service it selects. The Dispact bot panel belongs to the capture
 *  feature, so the page passes it in. It is told whether Dispact is selected,
 *  because a bot left from another choice must stay removable. */
export function MessagingProvidersPanel({
  dispactBot,
}: Readonly<{ dispactBot: (selected: boolean) => ReactNode }>) {
  const service = useMessengerService();
  const selected =
    service.data?.active_provider ?? service.data?.providers?.[0];
  return (
    <>
      <MessagingServiceSwitch />
      {dispactBot(selected === "dispact")}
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
  const reason = useId();
  return (
    <>
      <ChannelInstallations />
      <Panel title={t("messenger.apps")}>
        <PanelBody>
          {!canManage && <p id={reason}>{t("oauthApp.noWriteReason")}</p>}
          <ProviderList>
            <OAuthProviderRow
              provider={provider === "teams" ? "microsoft" : "slack"}
              refusedBy={canManage ? undefined : reason}
            />
          </ProviderList>
        </PanelBody>
      </Panel>
    </>
  );
}
