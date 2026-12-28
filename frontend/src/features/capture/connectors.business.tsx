// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { isTeam } from "../../components/readerteam";
import { RosterFailedLine, useRoster } from "../../components/roster";
import {
  Panel,
  PanelBody,
  PanelIntro,
  usePanelFocusAfterWrite,
} from "../../design-system/panel";
import { ProviderMark } from "../../design-system/provider-mark";
import { ProviderList } from "../../design-system/providerrow";
import { QueryStates } from "../../design-system/querystates";
import { useNow } from "../../format/now";
import { useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import {
  AddChannelDialog,
  useFlowHeldBy,
  useSetUpFocus,
} from "./connectors.addchannel";
import { ACCOUNT_STEP } from "./connectors.addchannel.model";
import {
  type BusinessAccount,
  type BusinessProvider,
  businessAccountsKey,
  businessRefusalCopy,
  businessTitles,
  disconnectBusinessAccount,
  useBusinessAccounts,
} from "./connectors.businessapi";
import {
  BusinessCredentialsDialog,
  BusinessReadersDialog,
  DisconnectAccountDialog,
} from "./connectors.businessdialogs";
import { retainsFailedWork } from "./connectors.businesshealth";
import {
  PROVIDER_CARD,
  PROVIDER_CHANNEL,
  PROVIDER_CHECK,
  PROVIDER_REAUTH,
} from "./connectors.businessproviders";
import { BusinessAccountRow, needsCredentials } from "./connectors.businessrow";
import { BusinessSetupDialog } from "./connectors.businesssetup";
import {
  ChannelSetUpRow,
  ChannelUnavailableRow,
  ChannelWithheldPanel,
  dropCachedConnection,
  useCaptureToggle,
} from "./connectors.channelrows";
import {
  ConversationHandlingDialog,
  type PlanAccount,
  planOpener,
} from "./connectors.conversationhandling";
import { metaAccess } from "./connectors.metaaccess";
import { RetryEventsOutcome, useRetryEvents } from "./connectors.retryevents";
import { useWhatsAppSignupReady } from "./connectors.whatsappsignup";

/** One provider's customer channel as a card: its accounts as rows, or the row
 *  that sets the first one up. `children` are rows after them, for the company app
 *  a provider signs in with, which the settings feature owns. A reader without
 *  `update` sees the card and why its rows are withheld: the list answers 403. */
export function BusinessAccountsPanel({
  provider,
  children,
}: Readonly<{ provider: BusinessProvider; children?: ReactNode }>) {
  const t = useT();
  const canChange = useCanWrite("channel_connection", "update");
  const title = t(businessTitles[provider]);
  if (!canChange)
    return (
      <ChannelWithheldPanel
        title={title}
        intro={t(PROVIDER_CARD[provider].intro)}
      >
        {children}
      </ChannelWithheldPanel>
    );
  return (
    <Panel title={title}>
      <BusinessAccountsBody provider={provider} title={title}>
        {children}
      </BusinessAccountsBody>
    </Panel>
  );
}

// Drawn inside the Panel, so a disconnect that removes its own row can hand
// focus to the panel's title.
function BusinessAccountsBody({
  provider,
  title,
  children,
}: Readonly<{
  provider: BusinessProvider;
  title: string;
  children?: ReactNode;
}>) {
  const t = useT();
  const qc = useQueryClient();
  const canConnect = useCanWrite("channel_connection", "create");
  const canChange = useCanWrite("channel_connection", "update");
  const canDisconnect = useCanWrite("channel_connection", "delete");
  // Connect with Meta again renews a number through the signup a connect runs.
  const reconnects =
    useWhatsAppSignupReady() && provider === "whatsapp" && canConnect;
  const now = useNow(60_000);
  const queryKey = businessAccountsKey(provider);
  const query = useBusinessAccounts(provider, { refetchInterval: 15000 });
  const roster = useRoster("team", true);
  const teams = (roster.data ?? []).filter(isTeam);
  const flow = useFlowHeldBy(provider);
  const capture = useCaptureToggle(queryKey);
  const retry = useRetryEvents(queryKey);
  const [settingUp, setSettingUp] = useState<BusinessAccount | null>(null);
  const [replacing, setReplacing] = useState<BusinessAccount | null>(null);
  const [changing, setChanging] = useState<BusinessAccount | null>(null);
  const [planning, setPlanning] = useState<PlanAccount | null>(null);
  const [disconnecting, setDisconnecting] = useState<BusinessAccount | null>(
    null,
  );
  const focus = usePanelFocusAfterWrite();
  const setUpFocus = useSetUpFocus();
  const disconnect = useMutation({
    mutationFn: (account: BusinessAccount) =>
      disconnectBusinessAccount(provider, account.id),
    onSuccess: async (_, account) => {
      focus.landed();
      setDisconnecting(null);
      await dropCachedConnection(qc, queryKey, account.id);
    },
  });
  const check = PROVIDER_CHECK[provider];
  const refresh = () => {
    void qc.invalidateQueries({ queryKey });
  };
  const card = PROVIDER_CARD[provider];
  // The guided steps ask the network again. A reader who may not connect, or
  // an account whose credentials were refused, gets the static guide to copy.
  const openSetup = (account: BusinessAccount) => {
    if (!canConnect || !canChange || account.status === "reauth_required") {
      setSettingUp(account);
      return;
    }
    setUpFocus.opened();
    const channel = PROVIDER_CHANNEL[provider];
    flow.open(channel, { step: ACCOUNT_STEP[channel], account: account.id });
  };
  const manages = (account: BusinessAccount) =>
    canChange && ["connected", "reauth_required"].includes(account.status);
  const mark = <ProviderMark providerKey={card.mark} />;
  return (
    <>
      <PanelBody>
        <PanelIntro>{t(card.intro)}</PanelIntro>
        {/* The list holds the read's states, so `children` stay drawn whatever
            the account read says: they are the app the accounts sign in with. */}
        <ProviderList headingLevel="h4">
          <QueryStates query={query} pendingLabel={title} keep>
            {query.data?.notConfigured && (
              <ChannelUnavailableRow mark={mark} name={t(card.empty)} />
            )}
            {query.data &&
              !query.data.notConfigured &&
              query.data.data.length === 0 && (
                <ChannelSetUpRow
                  mark={mark}
                  name={t(card.empty)}
                  facts={t(card.emptyFact)}
                  onSetUp={
                    canConnect
                      ? () => {
                          setUpFocus.opened();
                          flow.open(PROVIDER_CHANNEL[provider]);
                        }
                      : undefined
                  }
                />
              )}
            {(query.data?.data ?? []).map((account, _, accounts) => {
              const canManage = manages(account);
              const teamName =
                teams.find((team) => team.id === account.readerTeamId)?.name ??
                t("sharedMailboxes.unknownTeam");
              return (
                <BusinessAccountRow
                  provider={provider}
                  key={account.id}
                  account={account}
                  fixPrimary={
                    account ===
                    accounts.find(
                      (a) =>
                        manages(a) &&
                        (needsCredentials(a) || metaAccess(a, now) === "ended"),
                    )
                  }
                  reconnect={canManage && reconnects}
                  mark={mark}
                  now={now}
                  capture={canManage ? capture : undefined}
                  onSetup={() => openSetup(account)}
                  Check={check(account)}
                  refusalCopy={businessRefusalCopy[provider]}
                  reauthCopy={PROVIDER_REAUTH[provider]}
                  canManage={canManage}
                  onRetry={
                    canManage && retainsFailedWork(account)
                      ? () => retry.mutate(account.id)
                      : undefined
                  }
                  retryOutcome={
                    <RetryEventsOutcome retry={retry} account={account.id} />
                  }
                  onCredentials={
                    canManage ? () => setReplacing(account) : undefined
                  }
                  teamName={teamName}
                  onReaders={canManage ? () => setChanging(account) : undefined}
                  onPlan={planOpener(
                    canManage,
                    account,
                    account.name,
                    teamName,
                    setPlanning,
                  )}
                  onDisconnect={
                    canDisconnect && account.status !== "disconnected"
                      ? () => {
                          disconnect.reset();
                          focus.opened();
                          setDisconnecting(account);
                        }
                      : undefined
                  }
                />
              );
            })}
          </QueryStates>
          {children}
        </ProviderList>
        <RosterFailedLine kind="team" roster={roster} />
      </PanelBody>
      {settingUp && (
        <BusinessSetupDialog
          provider={provider}
          account={settingUp}
          onClose={() => setSettingUp(null)}
        />
      )}
      {replacing && (
        <BusinessCredentialsDialog
          provider={provider}
          account={replacing}
          onClose={() => setReplacing(null)}
          onDone={() => {
            setReplacing(null);
            refresh();
          }}
        />
      )}
      {/* Meta's login returns here, so a reload or the return opens the
          steps on this card without a press on Set up. */}
      {flow.held && canConnect && (
        <AddChannelDialog
          returnFocusTo={setUpFocus.target}
          onDone={setUpFocus.done}
          onClose={() => {
            setUpFocus.closed();
            refresh();
          }}
        />
      )}
      {planning && (
        <ConversationHandlingDialog
          account={planning}
          onClose={() => setPlanning(null)}
        />
      )}
      {changing && (
        <BusinessReadersDialog
          teams={teams}
          provider={provider}
          account={changing}
          onClose={() => setChanging(null)}
          onDone={() => setChanging(null)}
        />
      )}
      <DisconnectAccountDialog
        account={disconnecting}
        disconnect={disconnect}
        returnFocusTo={focus.target}
        onClose={() => setDisconnecting(null)}
      />
    </>
  );
}
