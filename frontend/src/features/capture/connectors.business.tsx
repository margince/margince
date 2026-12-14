// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Fragment, type ReactNode, useState } from "react";
import { isTeam, VISIBILITY_LABEL } from "../../components/readerteam";
import { RosterFailedLine, useRoster } from "../../components/roster";
import { Button } from "../../design-system/atoms";
import {
  Panel,
  PanelBody,
  PanelIntro,
  usePanelFocusAfterWrite,
} from "../../design-system/panel";
import { ProviderMark } from "../../design-system/provider-mark";
import { ProviderList, ProviderRow } from "../../design-system/providerrow";
import { QueryStates } from "../../design-system/querystates";
import { formatDateTime, formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { formatRelativeTime } from "../../format/relativetime";
import { useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useCanWrite } from "../../lib/capability";
import { labelFor } from "../../lib/labelfor";
import { useViewerZone } from "../../lib/viewerzone";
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
import {
  businessAccountProgressLines,
  businessAccountState,
  colleagueBatchReasons,
  credentialRefusal,
  deliveriesRefused,
  mediaFailureReason,
  refusalReason,
  retainsFailedWork,
  tokenRenewalTimes,
} from "./connectors.businesshealth";
import { FailedMediaNote } from "./connectors.businessmedia";
import {
  type CheckDialog,
  PROVIDER_CARD,
  PROVIDER_CHANNEL,
  PROVIDER_CHECK,
  PROVIDER_REAUTH,
} from "./connectors.businessproviders";
import { BusinessSetupDialog } from "./connectors.businesssetup";
import {
  CaptureButton,
  type CaptureToggle,
  ChannelSetUpRow,
  ChannelUnavailableRow,
  ChannelWithheldPanel,
  dropCachedConnection,
  useCaptureFocus,
  useCaptureToggle,
  useConnectionWriting,
} from "./connectors.channelrows";
import {
  ConversationHandlingDialog,
  handlingGap,
  type PlanAccount,
  planOpener,
  useHandlingLine,
  withHandling,
} from "./connectors.conversationhandling";
import {
  metaAccess,
  metaAccessReason,
  metaAccessTimes,
} from "./connectors.metaaccess";
import { RetryEventsOutcome, useRetryEvents } from "./connectors.retryevents";
import { MessagingRowMenu } from "./connectors.rowmenu";
import { WhatsAppReconnectButton } from "./connectors.whatsappreconnect";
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

// Refused deliveries and refused credentials are both fixed by new credentials.
// A refused credential is fixed only by new ones, so Replace credentials leads.
function needsCredentials(account: BusinessAccount): boolean {
  return (
    deliveriesRefused(account) ||
    account.status === "reauth_required" ||
    account.lastErrorClass === "auth"
  );
}

function BusinessAccountRow({
  account,
  mark,
  now,
  capture,
  teamName,
  onReaders,
  onPlan,
  onDisconnect,
  onSetup,
  Check,
  refusalCopy,
  reauthCopy,
  canManage,
  onRetry,
  retryOutcome,
  onCredentials,
  fixPrimary,
  reconnect,
}: Readonly<{
  account: BusinessAccount;
  mark: ReactNode;
  /** The panel's clock, so one timer serves every row. */
  now: number;
  /** Present when this reader may pause and resume the account's capture. */
  capture?: CaptureToggle;
  teamName: string;
  onReaders?: () => void;
  /** Opens the account's conversation handling. */
  onPlan?: () => void;
  onDisconnect?: () => void;
  onSetup: () => void;
  /** Check setup, which asks the provider about the account again, when the
   *  provider offers it for this account. */
  Check?: CheckDialog;
  refusalCopy: (typeof businessRefusalCopy)[BusinessProvider];
  /** Why the provider refused the credentials, where it says more than the
   *  plain advice to renew access. */
  reauthCopy?: MessageKey;
  canManage: boolean;
  onRetry?: () => void;
  retryOutcome: ReactNode;
  onCredentials?: () => void;
  /** The panel's first broken row draws its fix as the primary. */
  fixPrimary: boolean;
  /** This reader may run Connect with Meta again for the number. */
  reconnect: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const plural = usePlural();
  const date = (instant: string) => formatDateTime(instant, locale, zone);
  const count = (value: number) => formatNumber(value, locale);
  const health = rowHealth(account, now, refusalCopy, reauthCopy, {
    t,
    plural,
    date,
    count,
    relative: (instant) => formatRelativeTime(instant, locale, new Date(now)),
  });
  const access = health.metaAccess;
  const mediaFailure = mediaFailureReason(account, plural, count, date);
  const status = businessAccountState(account, health);
  const writing = useConnectionWriting(account.id);
  // Once Meta's access ends, only a new Connect with Meta renews it.
  const renewWithMeta = reconnect && access !== "lasting";
  const credentialsFirst =
    !renewWithMeta && onCredentials && needsCredentials(account);
  const capturing = account.captureEnabled !== false;
  const menuLabel = t("table.rowActions", { name: account.name });
  const { row: captureRow, focus: captureFocus } = useCaptureFocus(
    capturing,
    menuLabel,
  );
  const [checking, setChecking] = useState(false);
  const handling = useHandlingLine(account.id, onPlan !== undefined);
  let action: ReactNode;
  if (renewWithMeta) {
    action = <WhatsAppReconnectButton primary={fixPrimary} />;
  } else if (credentialsFirst) {
    action = (
      <Button
        aria-haspopup="dialog"
        variant={fixPrimary ? "primary" : undefined}
        onClick={onCredentials}
      >
        {t("connectors.business.replaceCredentials")}
      </Button>
    );
  } else if (capture && !capturing) {
    action = (
      <CaptureButton
        toggle={capture}
        id={account.id}
        enabled
        focus={captureFocus}
      />
    );
  }
  return (
    <div ref={captureRow}>
      <ProviderRow
        mark={mark}
        name={account.name}
        status={{ tone: status.tone, label: t(status.label) }}
        facts={withHandling(
          t("sharedMailboxes.readBy", {
            team: teamName,
            visibility: t(
              labelFor(VISIBILITY_LABEL, account.mailVisibility ?? "held"),
            ),
          }),
          handling.fact,
        )}
        reason={progressReason([
          ...businessAccountProgressLines(account, t, date, health),
          ...handlingGap(account.status, handling),
        ])}
        action={action}
        menu={
          <MessagingRowMenu
            label={menuLabel}
            pending={writing}
            onReaders={onReaders}
            onPlan={onPlan}
            onCredentials={credentialsFirst ? undefined : onCredentials}
            capture={
              // Resume is the row's action unless credentials hold that place.
              capture &&
              (capturing || credentialsFirst) && (
                <CaptureButton
                  toggle={capture}
                  id={account.id}
                  enabled={!capturing}
                  focus={captureFocus}
                />
              )
            }
            check={
              Check && canManage
                ? {
                    label: "connectors.whatsapp.checkSetup",
                    open: () => setChecking(true),
                  }
                : undefined
            }
            onSetup={onSetup}
            onRetry={onRetry}
            onDisconnect={onDisconnect}
          />
        }
      >
        {checking && Check && (
          <Check account={account} onClose={() => setChecking(false)} />
        )}
        <FailedMediaNote
          sentence={mediaFailure}
          latest={account.lastFailedMediaActivityId}
        />
        {retryOutcome}
      </ProviderRow>
    </div>
  );
}

/** What the row's state and reason are read with, beyond the account. A
 *  number's end of Meta access names its own fix, so it leads the renewal. */
function rowHealth(
  account: BusinessAccount,
  now: number,
  refusalCopy: (typeof businessRefusalCopy)[BusinessProvider],
  reauthCopy: MessageKey | undefined,
  words: Readonly<{
    t: ReturnType<typeof useT>;
    plural: ReturnType<typeof usePlural>;
    date: (instant: string) => string;
    count: (value: number) => string;
    relative: (instant: string) => string;
  }>,
) {
  const { t, plural, date, count } = words;
  return {
    now,
    metaAccess: metaAccess(account, now),
    refusal: refusalReason(account, refusalCopy, plural, count, date),
    renewal:
      metaAccessReason(account, t, date, now) ??
      credentialRefusal(account, t, reauthCopy),
    after: colleagueBatchReasons(account, plural, count),
    times: [
      ...tokenRenewalTimes(account, t, date, words.relative, now),
      ...metaAccessTimes(account, t, date, now),
    ],
  };
}

/** The row's reason, with its times on a line of their own under it. */
export function progressReason(lines: readonly string[]): ReactNode {
  return lines.map((line, index) => (
    <Fragment key={line}>
      {index > 0 && <br />}
      {line}
    </Fragment>
  ));
}
