// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { type LucideIcon, MessageCircle, MessagesSquare } from "lucide-react";
import { type ComponentType, Fragment, type ReactNode, useState } from "react";
import { isTeam, VISIBILITY_LABEL } from "../../components/readerteam";
import { RosterFailedLine, useRoster } from "../../components/roster";
import { Button } from "../../design-system/atoms";
import { OverflowMenu } from "../../design-system/overflowmenu";
import {
  Panel,
  PanelBody,
  PanelIntro,
  usePanelFocusAfterWrite,
} from "../../design-system/panel";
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
import type { CustomerChannel } from "./connectors.addchannel.model";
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
  deliveriesRefused,
  refusalReason,
  renewalRefusalReason,
  tokenRenewalTimes,
} from "./connectors.businesshealth";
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
  type PlanAccount,
  planOpener,
} from "./connectors.conversationhandling";
import { RetryEventsOutcome, useRetryEvents } from "./connectors.retryevents";
import { WhatsAppCheckDialog } from "./connectors.whatsappsetup";
import { ZaloCheckDialog } from "./connectors.zalocheck";

// The card's Set up opens the same guided steps as Add customer channel, so a
// provider's setup has one order and one set of instructions.
const PROVIDER_CHANNEL: Readonly<Record<BusinessProvider, CustomerChannel>> = {
  whatsapp: "whatsapp",
  "zalo-oa": "zalo",
};

type CheckDialog = ComponentType<
  Readonly<{ account: BusinessAccount; onClose: () => void }>
>;

// Check setup asks the provider about the account again. Zalo's check renews
// the tokens, which only a connected account still can.
const PROVIDER_CHECK: Readonly<
  Record<
    BusinessProvider,
    (account: BusinessAccount) => CheckDialog | undefined
  >
> = {
  whatsapp: () => WhatsAppCheckDialog,
  "zalo-oa": (account) =>
    account.status === "connected" ? ZaloCheckDialog : undefined,
};

const PROVIDER_CARD: Readonly<
  Record<
    BusinessProvider,
    Readonly<{
      mark: LucideIcon;
      intro: MessageKey;
      empty: MessageKey;
      emptyFact: MessageKey;
    }>
  >
> = {
  whatsapp: {
    mark: MessageCircle,
    intro: "connectors.channel.whatsappIntro",
    empty: "connectors.channel.whatsappNumber",
    emptyFact: "connectors.channel.whatsappFact",
  },
  "zalo-oa": {
    mark: MessagesSquare,
    intro: "connectors.channel.zaloIntro",
    empty: "connectors.channel.zaloName",
    emptyFact: "connectors.channel.zaloFact",
  },
};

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
  const Mark = card.mark;
  return (
    <>
      <PanelBody>
        <PanelIntro>{t(card.intro)}</PanelIntro>
        {/* The list holds the read's states, so `children` stay drawn whatever
            the account read says: they are the app the accounts sign in with. */}
        <ProviderList headingLevel="h4">
          <QueryStates query={query} pendingLabel={title} keep>
            {query.data?.notConfigured && (
              <ChannelUnavailableRow mark={<Mark />} name={t(card.empty)} />
            )}
            {query.data &&
              !query.data.notConfigured &&
              query.data.data.length === 0 && (
                <ChannelSetUpRow
                  mark={<Mark />}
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
            {(query.data?.data ?? []).map((account) => {
              const canManage =
                canChange &&
                ["connected", "reauth_required"].includes(account.status);
              const teamName =
                teams.find((team) => team.id === account.readerTeamId)?.name ??
                t("sharedMailboxes.unknownTeam");
              return (
                <BusinessAccountRow
                  key={account.id}
                  account={account}
                  mark={<Mark />}
                  now={now}
                  capture={canManage ? capture : undefined}
                  onSetup={() => setSettingUp(account)}
                  Check={check(account)}
                  refusalCopy={businessRefusalCopy[provider]}
                  canManage={canManage}
                  // No field says whether work is retained: an error class
                  // may be a sync failure. The row reports what was queued.
                  onRetry={
                    canManage && account.captureEnabled !== false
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
  canManage,
  onRetry,
  retryOutcome,
  onCredentials,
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
  canManage: boolean;
  onRetry?: () => void;
  retryOutcome: ReactNode;
  onCredentials?: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const plural = usePlural();
  const date = (instant: string) => formatDateTime(instant, locale, zone);
  const count = (value: number) => formatNumber(value, locale);
  const health = {
    now,
    refusal: refusalReason(account, refusalCopy, plural, count, date),
    renewal: renewalRefusalReason(account, t),
    after: colleagueBatchReasons(account, plural, count),
    times: tokenRenewalTimes(
      account,
      t,
      date,
      (instant) => formatRelativeTime(instant, locale, new Date(now)),
      now,
    ),
  };
  const status = businessAccountState(account, health);
  const writing = useConnectionWriting(account.id);
  const credentialsFirst =
    onCredentials &&
    (deliveriesRefused(account) || account.status === "reauth_required");
  const capturing = account.captureEnabled !== false;
  const menuLabel = t("table.rowActions", { name: account.name });
  const { row: captureRow, focus: captureFocus } = useCaptureFocus(
    capturing,
    menuLabel,
  );
  const [checking, setChecking] = useState(false);
  let action: ReactNode;
  if (credentialsFirst) {
    action = (
      <Button aria-haspopup="dialog" onClick={onCredentials}>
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
        facts={t("sharedMailboxes.readBy", {
          team: teamName,
          visibility: t(
            labelFor(VISIBILITY_LABEL, account.mailVisibility ?? "held"),
          ),
        })}
        reason={progressReason(
          businessAccountProgressLines(account, t, date, health),
        )}
        action={action}
        menu={
          <OverflowMenu label={menuLabel} pending={writing}>
            {onReaders && (
              <Button aria-haspopup="dialog" onClick={onReaders}>
                {t("connectors.tgbiz.changeReaders")}
              </Button>
            )}
            {onPlan && (
              <Button aria-haspopup="dialog" onClick={onPlan}>
                {t("chatplan.menu")}
              </Button>
            )}
            {onCredentials && !credentialsFirst && (
              <Button aria-haspopup="dialog" onClick={onCredentials}>
                {t("connectors.business.replaceCredentials")}
              </Button>
            )}
            {/* Resume is the row's action unless credentials hold that place. */}
            {capture && (capturing || credentialsFirst) && (
              <CaptureButton
                toggle={capture}
                id={account.id}
                enabled={!capturing}
                focus={captureFocus}
              />
            )}
            {Check && canManage && (
              <Button aria-haspopup="dialog" onClick={() => setChecking(true)}>
                {t("connectors.whatsapp.checkSetup")}
              </Button>
            )}
            <Button aria-haspopup="dialog" onClick={onSetup}>
              {t("connectors.business.setup")}
            </Button>
            {onRetry && (
              <Button onClick={onRetry}>
                {t("connectors.business.retryEvents")}
              </Button>
            )}
            {onDisconnect && (
              <Button
                variant="danger"
                aria-haspopup="dialog"
                onClick={onDisconnect}
              >
                {t("connectors.disconnect")}
              </Button>
            )}
          </OverflowMenu>
        }
      >
        {checking && Check && (
          <Check account={account} onClose={() => setChecking(false)} />
        )}
        {retryOutcome}
      </ProviderRow>
    </div>
  );
}

/** The row's reason, with its times on a line of their own under it. */
function progressReason(lines: readonly string[]): ReactNode {
  return lines.map((line, index) => (
    <Fragment key={line}>
      {index > 0 && <br />}
      {line}
    </Fragment>
  ));
}
