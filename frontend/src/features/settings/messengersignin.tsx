// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { MessengerAccountActions } from "../../components/messenger/messenger.account";
import {
  MESSENGER_PROVIDERS,
  type MessengerProvider,
  useMessengerIdentity,
  useMessengerSetup,
} from "../../components/messenger/messenger.queries";
import { useMessengerService } from "../../components/messenger/messenger.service";
import { Button, Disclosure } from "../../design-system/atoms";
import { CopyAction } from "../../design-system/clipboardcopy";
import { Panel, PanelBody } from "../../design-system/panel";
import { ProviderMark } from "../../design-system/provider-mark";
import { ProviderList, ProviderRow } from "../../design-system/providerrow";
import { QueryStates } from "../../design-system/querystates";
import { useT } from "../../i18n";
import { navigate } from "../../lib/router";
import { useViewerId } from "../../lib/session";
import { useCanOpenSettingsPage } from "../../lib/settingsreach";
import { settingsHref } from "../../lib/settingsrouting";

/** You → Connections → Messenger: the member's own sign-in to the company's
 *  chosen messaging service. Company setup stays under Admin. */
export function MessengerSignIn() {
  const t = useT();
  const canManage = useCanOpenSettingsPage("integrations");
  const service = useMessengerService();
  const selected =
    service.data?.active_provider ?? service.data?.providers?.[0];
  return (
    <Panel title={t("messenger.signInTitle")}>
      <PanelBody>
        <QueryStates query={service} pendingLabel={t("messenger.loading")}>
          {selected ? (
            <>
              <p>{t("messenger.signInHelp")}</p>
              <ProviderList>
                <ParticipantRow
                  provider={selected}
                  name={
                    MESSENGER_PROVIDERS.find((item) => item.value === selected)
                      ?.label ?? selected
                  }
                />
              </ProviderList>
            </>
          ) : (
            <p>{t("messenger.signInNoService")}</p>
          )}
        </QueryStates>
        {canManage && (
          <Button
            onClick={() => navigate(settingsHref("integrations", "telegram"))}
          >
            {t("messenger.companySetup")}
          </Button>
        )}
      </PanelBody>
    </Panel>
  );
}

function ParticipantRow({
  provider,
  name,
}: Readonly<{ provider: MessengerProvider; name: string }>) {
  const t = useT();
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
