// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type LucideIcon, MessagesSquare, Send } from "lucide-react";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Button } from "../../design-system/atoms";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { MenuGroup, OverflowMenu } from "../../design-system/overflowmenu";
import { usePanelFocusAfterWrite } from "../../design-system/panel";
import { ProviderListNote, ProviderRow } from "../../design-system/providerrow";
import { QueryStates } from "../../design-system/querystates";
import { formatDateTime } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useCanWrite } from "../../lib/capability";
import { statusLabel, statusTone } from "../../lib/connector-status";
import {
  problemCode,
  problemMessageOf,
  throwProblem,
  unwrap,
} from "../../lib/problem";
import { useMe } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import { BOT_COPY, type BotProvider } from "./botcopy";
import {
  CHANNEL_CONNECTIONS_KEY,
  channelConnectionsNotConfigured,
} from "./channelconfiguration";
import { BotEntity } from "./connectors.botentity";
import { pollStopped } from "./connectors.businesshealth";
import {
  ChannelSetUpRow,
  ChannelUnavailableRow,
  dropCachedConnection,
  useConnectionWriting,
} from "./connectors.channelrows";
import { RetryEventsOutcome, useRetryEvents } from "./connectors.retryevents";
import { TelegramSetupDialog } from "./connectors.telegramsetup";
import { BotConnectForm } from "./telegram-connect-form";

// The workspace's messaging bots: one per provider for the whole company, read
// from /channel-connections and gated on their own three grants. They sit on
// Integrations beside the other company wiring, not among a member's mailboxes.

type ChannelConnection = components["schemas"]["ChannelConnection"];

// Why a stopped Telegram bot stopped, one remedy per cause. The poller parks a
// bot as `error` when another reader holds its updates. It parks it as
// `reauth_required` when Telegram refuses its token.
const TELEGRAM_STOP_REASON: Partial<
  Readonly<Record<ChannelConnection["status"], MessageKey>>
> = {
  error: "connectors.telegramRivalReason",
  reauth_required: "connectors.telegramTokenReason",
};

/** Whether a bot no longer polls, so nothing reaches its linked accounts. */
export function botStopped(status: ChannelConnection["status"]): boolean {
  return Object.hasOwn(TELEGRAM_STOP_REASON, status);
}

/** The statuses the retry endpoint accepts; any other bot has nothing to replay. */
const RETRYABLE_STATUSES: ReadonlySet<ChannelConnection["status"]> = new Set([
  "connected",
  "reauth_required",
]);

/** Whether "Retry failed events" can act on a bot in this status. */
export function botRetryable(status: ChannelConnection["status"]): boolean {
  return RETRYABLE_STATUSES.has(status);
}

/** Why a stopped Telegram bot stopped, and what fixes it. */
export function botStopReason(
  status: ChannelConnection["status"],
): MessageKey | undefined {
  return TELEGRAM_STOP_REASON[status];
}

/** Why a connected bot is silent: when it last polled, or that it never has. */
export function notPolledReason(
  bot: Pick<ChannelConnection, "lastPolledAt">,
  t: ReturnType<typeof useT>,
  date: (instant: string) => string,
): string {
  return bot.lastPolledAt
    ? t("connectors.telegramNotPolled", { date: date(bot.lastPolledAt) })
    : t("connectors.telegramNeverPolled");
}

const BOT_MARK: Readonly<Record<BotProvider, LucideIcon>> = {
  telegram: Send,
  dispact: MessagesSquare,
};

type ChannelConnectionsResult = {
  // GET /channel-connections answers 503 when this deployment serves no
  // messaging channels or has no credential store to seal a bot token in. That
  // is a documented feature-off state, treated like the mail card's 501
  // not_implemented rather than as an error card.
  notConfigured: boolean;
  data: ChannelConnection[];
};

// The checked bot as the latest list has it, so a bot the poller parks while the
// check is open leads with its reason. A failed refresh keeps the last list.
function checkedConnection(
  result: ChannelConnectionsResult | undefined,
  id: string | null,
): ChannelConnection | undefined {
  return result?.data.find((connection) => connection.id === id);
}

export function useChannelConnections() {
  return useQuery({
    queryKey: CHANNEL_CONNECTIONS_KEY,
    // A worker can stop a bot at any time; its accounts show Paused only once
    // this list sees the new status. An install without messaging stays so.
    refetchInterval: (query) =>
      query.state.data?.notConfigured ? false : 15000,
    queryFn: async (): Promise<ChannelConnectionsResult> => {
      const { data, error, response } = await api.GET("/channel-connections");
      if (
        channelConnectionsNotConfigured(response.status, problemCode(error))
      ) {
        return { notConfigured: true, data: [] };
      }
      if (error) {
        throwProblem(error);
      }
      return { notConfigured: false, data: data.data };
    },
  });
}

// What the row says about polling: the two times, and why a silent bot is.
function botRowHealth(
  polled: boolean,
  connection: ChannelConnection,
  t: ReturnType<typeof useT>,
  date: (instant: string) => string,
) {
  const silent =
    polled && connection.status === "connected" && pollStopped(connection);
  const stopReason = polled ? botStopReason(connection.status) : undefined;
  let reason: string | undefined;
  if (stopReason) reason = t(stopReason);
  else if (silent) reason = notPolledReason(connection, t, date);
  const facts = [
    connection.address,
    polled && connection.lastPolledAt
      ? t("connectors.telegramLastPolled", {
          date: date(connection.lastPolledAt),
        })
      : null,
    polled && connection.lastUpdateAt
      ? t("connectors.telegramLastUpdate", {
          date: date(connection.lastUpdateAt),
        })
      : null,
  ]
    .filter(Boolean)
    .join(" · ");
  return { silent, reason, facts: facts || undefined };
}

// One live bot as a row: which bot on the left, whether it is live on the
// right, and its verbs in the menu. Replace token leads only when Telegram has
// refused the token, because that is the one fix the row asks for.
function BotConnectionRow({
  provider,
  connection,
  onEdit,
  onCheck,
  onRetry,
  retry,
  onDisconnect,
}: Readonly<{
  provider: BotProvider;
  connection: ChannelConnection;
  onEdit?: () => void;
  onCheck?: () => void;
  onRetry?: () => void;
  retry: ReturnType<typeof useRetryEvents>;
  onDisconnect?: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const date = (instant: string) => formatDateTime(instant, locale, zone);
  const { silent, reason, facts } = botRowHealth(
    provider === "telegram",
    connection,
    t,
    date,
  );
  const tone = silent ? "warning" : statusTone(connection.status);
  const Mark = BOT_MARK[provider];
  const account = `@${connection.channelLabel}`;
  const tokenFirst = onEdit && connection.status === "reauth_required";
  const writing = useConnectionWriting(connection.id);
  const menued = onCheck || (onEdit && !tokenFirst) || onRetry || onDisconnect;
  const replaceToken = onEdit && (
    <Button action="credentials" aria-haspopup="dialog" onClick={onEdit}>
      {t("connectors.telegramEditToken")}
    </Button>
  );
  return (
    // The wrapper names the row for its tests; the hairline between rows is
    // the list's, drawn between any two children.
    <div data-testid={`${provider}-connection`}>
      <ProviderRow
        mark={<Mark />}
        name={t(BOT_COPY[provider].title)}
        account={account}
        facts={facts}
        reason={reason}
        status={{
          tone: tone ?? "default",
          label: silent
            ? t("connectors.telegramNotPolling")
            : t(statusLabel(connection.status)),
        }}
        action={tokenFirst ? replaceToken : undefined}
        menu={
          menued && (
            <OverflowMenu
              label={t("table.rowActions", { name: account })}
              pending={writing}
              glyphs="action"
            >
              <MenuGroup>
                {onCheck && (
                  <Button
                    action="review"
                    aria-haspopup="dialog"
                    onClick={onCheck}
                  >
                    {t("connectors.telegramSetup.check")}
                  </Button>
                )}
                {!tokenFirst && replaceToken}
                {onRetry && (
                  <Button action="retry" onClick={onRetry}>
                    {t("connectors.business.retryEvents")}
                  </Button>
                )}
              </MenuGroup>
              {onDisconnect && (
                <MenuGroup>
                  <Button
                    action="disconnect"
                    variant="danger"
                    aria-haspopup="dialog"
                    onClick={onDisconnect}
                  >
                    {t("connectors.disconnect")}
                  </Button>
                </MenuGroup>
              )}
            </OverflowMenu>
          )
        }
      >
        {/* Only a Telegram bot talks to customers, so only it needs a company. */}
        {provider === "telegram" && (
          <BotEntity
            connection={connection}
            name={t("connectors.channel.telegram")}
          />
        )}
        <RetryEventsOutcome retry={retry} account={connection.id} />
      </ProviderRow>
    </div>
  );
}

// The setup check of one bot, led by the same reason its row gives.
function CheckedBotDialog({
  bot,
  onClose,
}: Readonly<{ bot: ChannelConnection; onClose: () => void }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const silent = bot.status === "connected" && pollStopped(bot);
  return (
    <TelegramSetupDialog
      connectionId={bot.id}
      username={bot.channelLabel}
      stopReason={botStopReason(bot.status)}
      silentNote={
        silent
          ? notPolledReason(bot, t, (instant) =>
              formatDateTime(instant, locale, zone),
            )
          : undefined
      }
      onClose={onClose}
    />
  );
}

// A bot row offers its edits and Disconnect; a Set up row offers Set up. A
// row with none of them needs the line that says why.
function offersNoVerb(
  botShown: boolean,
  setUpShown: boolean,
  can: Readonly<{ create: boolean; edit: boolean; disconnect: boolean }>,
) {
  return botShown ? !can.edit && !can.disconnect : setUpShown && !can.create;
}

// One provider's workspace bots, as rows for the caller's ProviderList, with
// the dialogs they open (each portals, so it adds no row to the list).
//
// A send needs one live bot for the workspace; with two, it sends nothing until
// an admin removes one here. So every connection gets a row, even out of use.
// Replace token PATCHes the row's bot in place of a disconnect and reconnect.
export function WorkspaceBotRows({
  provider,
  setUpFacts,
  onSetUp,
}: Readonly<{
  provider: BotProvider;
  /** What the provider's bot would do. Present, the provider shows a Set up
   *  row while it has no bot; absent, it shows only the bots it has. */
  setUpFacts?: MessageKey;
  /** Opens a guided setup in place of the bare token form. */
  onSetUp?: () => void;
}>) {
  const t = useT();
  const qc = useQueryClient();
  const query = useChannelConnections();
  const focus = usePanelFocusAfterWrite();
  const [connectOpen, setConnectOpen] = useState(false);
  const [editingConnection, setEditingConnection] =
    useState<ChannelConnection | null>(null);
  const [disconnecting, setDisconnecting] = useState<ChannelConnection | null>(
    null,
  );
  const [checkingId, setCheckingId] = useState<string | null>(null);
  const retry = useRetryEvents(CHANNEL_CONNECTIONS_KEY);
  const disconnect = useMutation({
    mutationFn: async (connection: ChannelConnection) => {
      unwrap(
        await api.DELETE("/channel-connections/{id}", {
          params: { path: { id: connection.id } },
        }),
      );
    },
    onSuccess: async (_, connection) => {
      focus.landed();
      setDisconnecting(null);
      await dropCachedConnection(qc, CHANNEL_CONNECTIONS_KEY, connection.id);
    },
  });
  // Three grants, three verbs: the seeded matrix moves them together for
  // admin and ops, but an operator may narrow one alone.
  const canCreate = useCanWrite("channel_connection", "create");
  const canEdit = useCanWrite("channel_connection", "update");
  const canDisconnect = useCanWrite("channel_connection", "delete");
  const me = useMe();
  const listed = query.data?.notConfigured ? undefined : query.data;
  const live = listed !== undefined;
  const connections = (listed?.data ?? []).filter(
    (connection) => connection.provider === provider,
  );
  // Every grant reads false until /me answers with its grants, so the line
  // waits for them.
  const readOnly =
    me.data?.authorization !== undefined &&
    live &&
    offersNoVerb(connections.length > 0, setUpFacts !== undefined, {
      create: canCreate,
      edit: canEdit,
      disconnect: canDisconnect,
    });
  const checking = checkedConnection(query.data, checkingId);
  const closeForms = () => {
    setConnectOpen(false);
    setEditingConnection(null);
  };
  // A new bot replaces its Set up row. A renewed token moves Replace token into
  // the menu. Either write removes the press that opened the form.
  const afterConnect = () => {
    if (!editingConnection || editingConnection.status === "reauth_required")
      focus.landed();
    closeForms();
  };
  const openForm = (connection: ChannelConnection | null) => {
    focus.opened();
    if (connection) setEditingConnection(connection);
    else setConnectOpen(true);
  };
  const Mark = BOT_MARK[provider];
  const name = t(BOT_COPY[provider].title);
  return (
    <>
      {setUpFacts && query.data?.notConfigured && (
        <ChannelUnavailableRow mark={<Mark />} name={name} />
      )}
      {setUpFacts && live && connections.length === 0 && (
        <ChannelSetUpRow
          mark={<Mark />}
          name={name}
          facts={t(setUpFacts)}
          onSetUp={canCreate ? (onSetUp ?? (() => openForm(null))) : undefined}
        />
      )}
      {connections.map((connection) => (
        <BotConnectionRow
          key={connection.id}
          provider={provider}
          connection={connection}
          onRetry={
            canEdit &&
            provider === "telegram" &&
            botRetryable(connection.status)
              ? () => retry.mutate(connection.id)
              : undefined
          }
          retry={retry}
          onEdit={canEdit ? () => openForm(connection) : undefined}
          onCheck={
            canEdit && provider === "telegram"
              ? () => setCheckingId(connection.id)
              : undefined
          }
          onDisconnect={
            canDisconnect
              ? () => {
                  disconnect.reset();
                  focus.opened();
                  setDisconnecting(connection);
                }
              : undefined
          }
        />
      ))}
      {readOnly && (
        <ProviderListNote>{t("connectors.telegramReadOnly")}</ProviderListNote>
      )}
      <BotConnectForm
        provider={provider}
        // Keyed to the row that opened it, so the form never carries one
        // connection's in-progress state onto another's rotation.
        key={editingConnection?.id ?? "new"}
        open={connectOpen || editingConnection !== null}
        connection={editingConnection ?? undefined}
        onClose={closeForms}
        onConnected={afterConnect}
        returnFocusTo={focus.target}
      />
      {checking && (
        <CheckedBotDialog bot={checking} onClose={() => setCheckingId(null)} />
      )}
      <ConfirmModal
        open={disconnecting !== null}
        onClose={() => setDisconnecting(null)}
        // A removed bot takes its row and menu with it once the list reloads.
        returnFocusTo={focus.target}
        title={t("connectors.telegramDisconnectTitle")}
        confirmLabel={t("connectors.disconnect")}
        confirmVariant="danger"
        pending={disconnect.isPending}
        error={
          disconnect.isError ? problemMessageOf(disconnect.error, t) : null
        }
        onConfirm={() => {
          if (disconnecting) {
            disconnect.mutate(disconnecting);
          }
        }}
      >
        <DisconnectBody provider={provider} />
      </ConfirmModal>
    </>
  );
}

/** The Dispact bot's rows for the company service card, behind the read of
 *  the bot list, so a failed first read shows its error and Retry. */
export function DispactBotRows({
  setUpFacts,
}: Readonly<{ setUpFacts?: MessageKey }>) {
  const t = useT();
  const query = useChannelConnections();
  return (
    <QueryStates query={query} pendingLabel={t(BOT_COPY.dispact.title)} keep>
      <WorkspaceBotRows provider="dispact" setUpFacts={setUpFacts} />
    </QueryStates>
  );
}

function DisconnectBody({ provider }: Readonly<{ provider: BotProvider }>) {
  const t = useT();
  const { disconnectBody, disconnectUnlinks } = BOT_COPY[provider];
  return (
    <>
      <p>{t(disconnectBody)}</p>
      {disconnectUnlinks && <p>{t(disconnectUnlinks)}</p>}
    </>
  );
}
