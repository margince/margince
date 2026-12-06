// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type LucideIcon, MessagesSquare, RefreshCw, Send } from "lucide-react";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Button, EmptyState } from "../../design-system/atoms";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { ErrorLine } from "../../design-system/errorline";
import { Panel, PanelBody, PanelIntro } from "../../design-system/panel";
import { ProviderList, ProviderRow } from "../../design-system/providerrow";
import { QueryStates } from "../../design-system/querystates";
import { formatDateTime, formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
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
import { channelConnectionsNotConfigured } from "./channelconfiguration";
import { pollStopped } from "./connectors.businesshealth";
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
    queryKey: ["channel-connections"],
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

// One live bot as a row. Which bot it is sits on the left and whether it is live
// on the right. Then come whichever of the two verbs that change it this reader
// holds.
function BotConnectionRow({
  provider,
  connection,
  retrying,
  onEdit,
  onCheck,
  onRetry,
  onDisconnect,
}: Readonly<{
  provider: BotProvider;
  connection: ChannelConnection;
  retrying?: boolean;
  onEdit?: () => void;
  onCheck?: () => void;
  onRetry?: () => void;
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
  return (
    // The wrapper names the row for its tests; the hairline between rows is
    // the list's, drawn between any two children.
    <div data-testid={`${provider}-connection`}>
      <ProviderRow
        mark={<Mark />}
        name={t(BOT_COPY[provider].name)}
        account={`@${connection.channelLabel}`}
        facts={facts}
        reason={reason}
        status={{
          tone: tone ?? "default",
          label: silent
            ? t("connectors.telegramNotPolling")
            : t(statusLabel(connection.status)),
        }}
        action={
          onEdit || onCheck || onRetry || onDisconnect ? (
            <>
              {onRetry && (
                <Button pending={retrying} onClick={onRetry}>
                  {t("connectors.business.retryEvents")}
                </Button>
              )}
              {onCheck && (
                <Button aria-haspopup="dialog" onClick={onCheck}>
                  {t("connectors.telegramSetup.check")}
                </Button>
              )}
              {onEdit && (
                <Button aria-haspopup="dialog" onClick={onEdit}>
                  <RefreshCw aria-hidden /> {t("connectors.telegramEditToken")}
                </Button>
              )}
              {onDisconnect && (
                <Button
                  variant="ghost"
                  aria-haspopup="dialog"
                  onClick={onDisconnect}
                >
                  {t("connectors.disconnect")}
                </Button>
              )}
            </>
          ) : undefined
        }
      />
    </div>
  );
}

function useBotRetry() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (id: string) =>
      unwrap(
        await api.POST("/channel-connections/{id}/retry", {
          params: { path: { id } },
        }),
      ),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["channel-connections"] });
    },
  });
}

function BotRetryOutcome({
  retry,
}: Readonly<{ retry: ReturnType<typeof useBotRetry> }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  if (retry.isError) {
    return (
      <PanelBody>
        <ErrorLine error={retry.error} />
      </PanelBody>
    );
  }
  if (!retry.data) return null;
  return (
    <PanelBody>
      {plural("connectors.business.retryResult", retry.data.retried, {
        count: formatNumber(retry.data.retried, locale),
      })}
    </PanelBody>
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

// One provider's workspace bot, as its own panel.
//
// A bot connects for the WHOLE workspace rather than per-user (Task 17,
// design §9.1/§9.2), and a send needs exactly one of them: with a second
// live bot the workspace can send nothing at all until an admin removes it.
// This panel is the only surface that can, so it must show every connection
// the list returns — a bot it hides is a bot nobody can disconnect. Every one
// of them is a row of its own for exactly that reason.
//
// Each provider's panel shows only its own connections, so between them every
// connection the list returns has a row.
//
// Editing goes through the same BotConnectForm modal, whose PATCH takes
// the place of a disconnect-reconnect cycle (§9.2). The panel mounts one
// form instance, keyed to whichever row opened it.
export function WorkspaceBotPanel({
  provider,
  onlyWhenConnected = false,
}: Readonly<{
  provider: BotProvider;
  /** Draws nothing until a bot of this provider exists, so a panel that is
   *  otherwise out of place still lets an admin inspect and remove one. */
  onlyWhenConnected?: boolean;
}>) {
  const t = useT();
  const copy = BOT_COPY[provider];
  const Mark = BOT_MARK[provider];
  const qc = useQueryClient();
  const query = useChannelConnections();
  const [connectOpen, setConnectOpen] = useState(false);
  const [editingConnection, setEditingConnection] =
    useState<ChannelConnection | null>(null);
  const [disconnecting, setDisconnecting] = useState<ChannelConnection | null>(
    null,
  );
  const [checkingId, setCheckingId] = useState<string | null>(null);
  const retry = useBotRetry();
  const disconnect = useMutation({
    mutationFn: async (connection: ChannelConnection) => {
      unwrap(
        await api.DELETE("/channel-connections/{id}", {
          params: { path: { id: connection.id } },
        }),
      );
    },
    onSuccess: () => {
      setDisconnecting(null);
      void qc.invalidateQueries({ queryKey: ["channel-connections"] });
    },
  });

  // Three grants, three verbs: the seeded matrix moves them together for
  // admin and ops, but an operator may narrow one alone.
  const canCreate = useCanWrite("channel_connection", "create");
  const canEdit = useCanWrite("channel_connection", "update");
  const canDisconnect = useCanWrite("channel_connection", "delete");
  // The probe, not just its answer: every grant reads false while /me is in
  // flight, and the read-only line must not flash at an admin on each load.
  const me = useMe();
  const live = query.isSuccess && !query.data.notConfigured;
  const connections = live
    ? query.data.data.filter((connection) => connection.provider === provider)
    : [];
  const checking = checkedConnection(query.data, checkingId);
  // A deployment with no messaging channels withholds the verbs from every
  // seat, so the not-configured notice is the reason and this line stays quiet.
  const readOnly =
    me.isSuccess && live && !canCreate && !canEdit && !canDisconnect;
  const closeForms = () => {
    setConnectOpen(false);
    setEditingConnection(null);
  };
  if (onlyWhenConnected && connections.length === 0) return null;
  return (
    <Panel
      title={t(copy.title)}
      // The connect verb in the header, the shape every connections card takes;
      // as a zero-state row it named the card's own subject twice.
      titleAction={
        canCreate &&
        live &&
        connections.length === 0 && (
          <Button
            data-testid={`${provider}-connect`}
            onClick={() => setConnectOpen(true)}
          >
            <Mark aria-hidden /> {t(copy.connectCta)}
          </Button>
        )
      }
    >
      <PanelBody>
        {/* In the BODY, not `Panel`'s `sub`. A description in the header band
            raises that band's own height, so this card's title sat lower than
            every sibling's on the tab and the whole page lost its beat over one
            sentence. Read here it is also the first thing under the title
            rather than a second line competing with it. */}
        <PanelIntro>{t(copy.sub)}</PanelIntro>
        {readOnly && (
          <PanelIntro>{t("connectors.telegramReadOnly")}</PanelIntro>
        )}
        <QueryStates query={query} pendingLabel={t(copy.title)}>
          {query.data?.notConfigured && (
            <EmptyState
              plate
              title={t("connectors.telegramNotConfiguredTitle")}
            >
              {t("connectors.telegramNotConfigured")}
            </EmptyState>
          )}
          {/* The connect verb is in the header, so the plate only says what a
              bot here would do. */}
          {live && connections.length === 0 && (
            <EmptyState plate title={t("connectors.telegramEmptyTitle")}>
              {t(copy.emptyNote)}
            </EmptyState>
          )}
          {connections.length > 0 && (
            <ProviderList>
              {connections.map((connection) => (
                <BotConnectionRow
                  key={connection.id}
                  provider={provider}
                  connection={connection}
                  retrying={
                    retry.isPending && retry.variables === connection.id
                  }
                  onRetry={
                    canEdit &&
                    provider === "telegram" &&
                    botRetryable(connection.status)
                      ? () => retry.mutate(connection.id)
                      : undefined
                  }
                  onEdit={
                    canEdit ? () => setEditingConnection(connection) : undefined
                  }
                  onCheck={
                    canEdit && provider === "telegram"
                      ? () => setCheckingId(connection.id)
                      : undefined
                  }
                  onDisconnect={
                    canDisconnect
                      ? () => setDisconnecting(connection)
                      : undefined
                  }
                />
              ))}
            </ProviderList>
          )}
        </QueryStates>
      </PanelBody>
      <BotRetryOutcome retry={retry} />
      <BotConnectForm
        provider={provider}
        // Keyed to the row that opened it, so the form never carries one
        // connection's in-progress state onto another's rotation.
        key={editingConnection?.id ?? "new"}
        open={connectOpen || editingConnection !== null}
        connection={editingConnection ?? undefined}
        onClose={closeForms}
        onConnected={closeForms}
      />
      {checking && (
        <CheckedBotDialog bot={checking} onClose={() => setCheckingId(null)} />
      )}
      <ConfirmModal
        open={disconnecting !== null}
        onClose={() => setDisconnecting(null)}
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
    </Panel>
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
