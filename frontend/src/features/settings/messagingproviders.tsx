// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId } from "react";
import { MessengerAccountActions } from "../../components/messenger/messenger.account";
import {
  MESSENGER_PROVIDERS,
  type MessengerProvider,
  useMessengerIdentity,
  useMessengerSetup,
} from "../../components/messenger/messenger.queries";
import { useMessengerService } from "../../components/messenger/messenger.service";
import { AppLink } from "../../design-system/applink";
import { Disclosure } from "../../design-system/atoms";
import { CopyAction } from "../../design-system/clipboardcopy";
import { Panel, PanelBody } from "../../design-system/panel";
import { ProviderMark } from "../../design-system/provider-mark";
import { ProviderList, ProviderRow } from "../../design-system/providerrow";
import { QueryStates } from "../../design-system/querystates";
import { useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { routeHash } from "../../lib/router";
import { useViewerId } from "../../lib/session";
import { settingsHref } from "../../lib/settingsrouting";
import { ChannelInstallations } from "./channelinstallations";
import { MessagingServiceSwitch } from "./messagingserviceswitch";
import { OAuthProviderRow } from "./oauth-apps-card";

export function MessagingProvidersPanel() {
  const t = useT();
  const canManage = useCanWrite("capture_settings", "update");
  const reason = useId();
  const service = useMessengerService();
  const selected =
    service.data?.active_provider ?? service.data?.providers?.[0];
  if (!selected)
    return (
      <>
        <MessagingServiceSwitch />
        <p>{t("messenger.chooseService")}</p>
      </>
    );
  return (
    <>
      <MessagingServiceSwitch />
      <ChannelInstallations />
      <Panel title={t("messenger.apps")}>
        <PanelBody>
          {!canManage && <p id={reason}>{t("oauthApp.noWriteReason")}</p>}
          <ProviderList>
            {(!selected || selected === "slack") && (
              <OAuthProviderRow
                provider="slack"
                refusedBy={canManage ? undefined : reason}
              />
            )}
            {(!selected || selected === "teams") && (
              <OAuthProviderRow
                provider="microsoft"
                refusedBy={canManage ? undefined : reason}
              />
            )}
          </ProviderList>
        </PanelBody>
      </Panel>
    </>
  );
}

export function MessengerSeatPanel() {
  const t = useT();
  const service = useMessengerService();
  const selected =
    service.data?.active_provider ?? service.data?.providers?.[0];
  const provider = MESSENGER_PROVIDERS.find(
    (entry) => entry.value === selected,
  );
  return (
    <Panel title={t("messenger.myAccounts")}>
      <PanelBody>
        <QueryStates query={service} pendingLabel={t("messenger.loading")}>
          {provider ? (
            <ProviderList>
              <ParticipantRow provider={provider.value} name={provider.label} />
            </ProviderList>
          ) : (
            <p>{t("messenger.unavailable")}</p>
          )}
        </QueryStates>
      </PanelBody>
    </Panel>
  );
}

function ParticipantRow({
  provider,
  name,
}: Readonly<{ provider: MessengerProvider; name: string }>) {
  const t = useT();
  const canManage = useCanWrite("capture_settings", "update");
  const seat = useViewerId();
  const identity = useMessengerIdentity(provider, Boolean(seat), seat);
  const setup = useMessengerSetup(provider);
  const value = identity.data;
  return (
    <ProviderRow
      mark={<ProviderMark providerKey={provider} />}
      name={name}
      account={value?.sender?.name}
    >
      <QueryStates query={identity} pendingLabel={t("messenger.loading")}>
        <MessengerAccountActions
          provider={provider}
          state={value?.state}
          showSettings={false}
        />
      </QueryStates>
      {canManage && setup.data?.configured === false && (
        <AppLink href={routeHash(settingsHref("integrations", "telegram"))}>
          {t("settings.tab.integrations")}
        </AppLink>
      )}
      <Disclosure summary={t("messenger.setupDetails")}>
        <QueryStates query={setup} pendingLabel={t("messenger.loading")}>
          {setup.data && (
            <>
              <p>
                {t(
                  setup.data.configured
                    ? "messenger.appReady"
                    : "messenger.appMissing",
                )}
              </p>
              {provider === "teams" && <p>{t("messenger.teamsTenant")}</p>}
              {setup.data.callback_url && (
                <CopyAction
                  text={setup.data.callback_url}
                  labels={{
                    copy: t("oauthApp.copy"),
                    copied: t("oauthApp.redirectCopied"),
                    remedy: t("oauthApp.redirectCopyFailed"),
                  }}
                />
              )}
              <p>{t("messenger.participantScopes")}</p>
              <ul>
                {setup.data.participant_scopes.map((scope) => (
                  <li key={scope}>{scope}</li>
                ))}
              </ul>
            </>
          )}
        </QueryStates>
      </Disclosure>
    </ProviderRow>
  );
}
