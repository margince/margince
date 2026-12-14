// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useId, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { isTeam, VISIBILITY_LABEL } from "../../components/readerteam";
import { RosterFailedLine, useRoster } from "../../components/roster";
import { Button } from "../../design-system/atoms";
import { ConfirmModal } from "../../design-system/confirmmodal";
import {
  PanelBody,
  PanelGroupHead,
  usePanelFocusAfterWrite,
} from "../../design-system/panel";
import { ProviderMark } from "../../design-system/provider-mark";
import { ProviderList, ProviderRow } from "../../design-system/providerrow";
import { QueryStates } from "../../design-system/querystates";
import { formatDateTime, formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useCanWrite } from "../../lib/capability";
import { labelFor } from "../../lib/labelfor";
import { problemMessageOf, throwProblem, unwrap } from "../../lib/problem";
import { useRecordFocus } from "../../lib/recordfocus";
import { useViewerZone } from "../../lib/viewerzone";
import { BUSINESS_LINKS_KEY } from "./channelconfiguration";
import { botStopped, linkedStopReason } from "./connectors.botstatus";
import { progressReason } from "./connectors.business";
import {
  businessAccountProgressLines,
  businessAccountState,
  pollStopped,
  reapprovalReason,
  retainsFailedWork,
} from "./connectors.businesshealth";
import { TelegramOwnerGuide } from "./connectors.businesssetup";
import {
  CaptureButton,
  type CaptureToggle,
  ChannelSetUpRow,
  dropCachedConnection,
  namedRowProps,
  readerFields,
  updateCachedConnection,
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
import { RetryEventsOutcome, useRetryEvents } from "./connectors.retryevents";
import { MessagingRowMenu } from "./connectors.rowmenu";
import { CheckedBotDialog } from "./connectors.telegram";
import {
  ApproveBusinessDialog,
  BusinessVisibilityDialog,
} from "./connectors.telegrambusiness.dialogs";
import "./connectors.css";

// The Telegram Business accounts whose owners linked the workspace's bot inside
// Telegram. A link waits here until an admin approves it as a company account;
// nothing from it is stored before that.

type BusinessConnection = components["schemas"]["TelegramBusinessConnection"];
type ChannelConnection = components["schemas"]["ChannelConnection"];

/** The linked accounts, read again on `interval` while a link may arrive. */
export function useBusinessConnections(enabled: boolean, interval = 15000) {
  return useQuery({
    queryKey: BUSINESS_LINKS_KEY,
    enabled,
    refetchInterval: interval,
    queryFn: async (): Promise<BusinessConnection[]> => {
      const { data, error } = await api.GET(
        "/channel-connections/telegram-business",
      );
      if (error) {
        throwProblem(error);
      }
      return data.data;
    },
  });
}

/** Who reads an approved account: its reader team and the seat's visibility.
 *  A member's own account has no team and holds each chat. */
export function readers(
  connection: BusinessConnection,
  teamName: string,
  t: ReturnType<typeof useT>,
): string | null {
  const { mailVisibility } = connection;
  if (mailVisibility === "classified") {
    return t("connectors.tgbiz.ownAccount");
  }
  if (!connection.readerTeamId || !mailVisibility) {
    return null;
  }
  return t("sharedMailboxes.readBy", {
    team: teamName,
    visibility: t(labelFor(VISIBILITY_LABEL, mailVisibility)),
  });
}

// An approval's answer is a snapshot that may predate a pause another admin
// made since, so the cache takes only the fields approving sets.
function approvalFields(approved: BusinessConnection) {
  const {
    status,
    approvedAt,
    seatId,
    readerTeamId,
    mailVisibility,
    linkChangedAt,
    heldForApproval,
  } = approved;
  return {
    status,
    approvedAt,
    seatId,
    readerTeamId,
    mailVisibility,
    linkChangedAt,
    heldForApproval,
  };
}

function BusinessRow({
  connection,
  now,
  teamName,
  stopped,
  stopCause,
  onCheck,
  onSetUp,
  capture,
  onApprove,
  onVisibility,
  onPlan,
  onDisconnect,
  onRetry,
  retryOutcome,
  approvePrimary,
}: Readonly<{
  connection: BusinessConnection;
  teamName: string;
  /** The panel's clock, so one timer serves every row. */
  now: number;
  /** The bot that carries this account is not polling. */
  stopped: boolean;
  /** Why it stopped, when the bot's status says. */
  stopCause?: MessageKey;
  /** Checks the bot this account's messages come through. */
  onCheck: () => void;
  /** Opens the guided steps, whose first step checks the bot again. */
  onSetUp?: () => void;
  /** Present when this reader may pause and resume the account's capture. */
  capture?: CaptureToggle;
  onApprove?: () => void;
  onVisibility?: () => void;
  /** Opens the account's conversation handling. */
  onPlan?: () => void;
  onDisconnect?: () => void;
  onRetry?: () => void;
  retryOutcome: ReactNode;
  /** The panel's first account waiting for approval draws Approve as the primary. */
  approvePrimary: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const plural = usePlural();
  const date = (instant: string) => formatDateTime(instant, locale, zone);
  const health = {
    now,
    botStopped: stopped,
    botCause: stopCause,
    credentialsOnBot: true,
    reapproval: reapprovalReason(
      connection,
      { t, plural },
      (count) => formatNumber(count, locale),
      date,
    ),
  };
  const status = businessAccountState(connection, health);
  const writing = useConnectionWriting(connection.id);
  const connected = connection.status === "connected";
  const approve = connection.status === "pending_approval" && onApprove;
  const readBy = readers(connection, teamName, t);
  const changeReaders = connected && connection.readerTeamId && onVisibility;
  const plan = connected && onPlan;
  const handling = useHandlingLine(connection.id, Boolean(plan));
  const toggle = connected ? capture : undefined;
  const capturing = connection.captureEnabled !== false;
  const menuLabel = t("table.rowActions", { name: connection.ownerLabel });
  const { row: captureRow, focus: captureFocus } = useCaptureFocus(
    capturing,
    menuLabel,
  );
  const named = useRecordFocus(captureRow, connection.id);
  let action: ReactNode;
  if (approve) {
    action = (
      <Button
        aria-haspopup="dialog"
        variant={approvePrimary ? "primary" : undefined}
        onClick={onApprove}
      >
        {t("connectors.tgbiz.approve")}
      </Button>
    );
  } else if (toggle && !capturing) {
    action = (
      <CaptureButton
        toggle={toggle}
        id={connection.id}
        enabled
        focus={captureFocus}
      />
    );
  }
  const pause = toggle && capturing;
  return (
    <div
      data-testid="telegram-business-connection"
      ref={captureRow}
      {...namedRowProps(named)}
    >
      <ProviderRow
        mark={<ProviderMark providerKey="telegram" />}
        name={connection.ownerLabel}
        status={{ tone: status.tone, label: t(status.label) }}
        facts={withHandling(readBy, handling.fact)}
        reason={progressReason([
          ...businessAccountProgressLines(connection, t, date, health),
          ...handlingGap(connection.status, handling),
        ])}
        action={action}
        menu={
          <MessagingRowMenu
            label={menuLabel}
            pending={writing}
            onReaders={changeReaders ? onVisibility : undefined}
            onPlan={plan ? onPlan : undefined}
            capture={
              pause && (
                <CaptureButton
                  toggle={toggle}
                  id={connection.id}
                  enabled={false}
                  focus={captureFocus}
                />
              )
            }
            check={{ label: "connectors.telegramSetup.check", open: onCheck }}
            onSetup={onSetUp}
            onRetry={onRetry}
            onDisconnect={onDisconnect}
          />
        }
      >
        {retryOutcome}
      </ProviderRow>
    </div>
  );
}

/** The Telegram Business accounts linked to the company bot, as a group of the
 *  Telegram card. The caller draws it only for a reader who holds update and
 *  while the bot exists: the list answers 403 to anyone else, and a link can
 *  only exist while its bot does. */
export function TelegramBusinessRows({
  bot,
  onSetUp,
}: Readonly<{
  bot: ChannelConnection;
  /** Opens the guided setup that shows an owner how to link an account. */
  onSetUp?: () => void;
}>) {
  const t = useT();
  const qc = useQueryClient();
  const canDisconnect = useCanWrite("channel_connection", "delete");
  const now = useNow(60_000);
  const query = useBusinessConnections(true);
  const roster = useRoster("team", true);
  const teams = (roster.data ?? []).filter(isTeam);
  const teamName = (id: string | null | undefined) =>
    teams.find((team) => team.id === id)?.name ??
    t("sharedMailboxes.unknownTeam");
  const titleId = useId();
  const focus = usePanelFocusAfterWrite(() => document.getElementById(titleId));
  const [approving, setApproving] = useState<BusinessConnection | null>(null);
  const [changing, setChanging] = useState<BusinessConnection | null>(null);
  const [planning, setPlanning] = useState<PlanAccount | null>(null);
  const [disconnecting, setDisconnecting] = useState<BusinessConnection | null>(
    null,
  );
  const [checkingBot, setCheckingBot] = useState(false);
  const [guiding, setGuiding] = useState(false);
  const guide = onSetUp ?? (() => setGuiding(true));
  const refresh = () => qc.invalidateQueries({ queryKey: BUSINESS_LINKS_KEY });
  const retry = useRetryEvents(BUSINESS_LINKS_KEY);
  const capture = useCaptureToggle(BUSINESS_LINKS_KEY);
  const disconnect = useMutation({
    mutationFn: async (connection: BusinessConnection) => {
      unwrap(
        await api.DELETE("/channel-connections/telegram-business/{id}", {
          params: { path: { id: connection.id } },
        }),
      );
    },
    onSuccess: async (_, connection) => {
      focus.landed();
      setDisconnecting(null);
      await dropCachedConnection(qc, BUSINESS_LINKS_KEY, connection.id);
    },
  });
  const connections = query.data ?? [];
  // One primary in the panel: a refused bot token leads, as the bot row's
  // Replace token, so no account's Approve is filled beside it.
  const firstPending =
    bot.status === "reauth_required"
      ? undefined
      : connections.find(
          (connection) => connection.status === "pending_approval",
        );
  const closeDisconnect = () => {
    setDisconnecting(null);
    disconnect.reset();
  };
  const owner = disconnecting?.ownerLabel ?? "";
  const group = t("connectors.channel.businessGroup");
  return (
    <>
      <PanelGroupHead
        level="h4"
        title={
          <span id={titleId} tabIndex={-1}>
            {group}
          </span>
        }
      />
      <PanelBody>
        <QueryStates query={query} pendingLabel={group} keep>
          <ProviderList headingLevel="h5">
            {query.data?.length === 0 && (
              <ChannelSetUpRow
                mark={<ProviderMark providerKey="telegram" />}
                name={t("connectors.tgbiz.title")}
                facts={t("connectors.channel.businessFact")}
                onSetUp={onSetUp}
              />
            )}
            {connections.map((connection) => (
              <BusinessRow
                key={connection.id}
                connection={connection}
                approvePrimary={connection === firstPending}
                now={now}
                stopped={botStopped(bot.status) || pollStopped(bot)}
                stopCause={linkedStopReason(bot.status)}
                onCheck={() => setCheckingBot(true)}
                onSetUp={guide}
                capture={capture}
                onRetry={
                  connection.status === "connected" &&
                  retainsFailedWork(connection)
                    ? () => retry.mutate(connection.id)
                    : undefined
                }
                teamName={teamName(connection.readerTeamId)}
                retryOutcome={
                  <RetryEventsOutcome retry={retry} account={connection.id} />
                }
                onApprove={() => {
                  focus.opened();
                  setApproving(connection);
                }}
                onVisibility={() => setChanging(connection)}
                onPlan={planOpener(
                  true,
                  connection,
                  connection.ownerLabel,
                  teamName(connection.readerTeamId),
                  setPlanning,
                )}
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
          </ProviderList>
        </QueryStates>
        <RosterFailedLine kind="team" roster={roster} />
      </PanelBody>
      {approving && (
        <ApproveBusinessDialog
          connection={approving}
          teams={teams}
          onClose={() => setApproving(null)}
          returnFocusTo={focus.target}
          onDone={(approved) => {
            // An approved row has no Approve button left to take focus back.
            focus.landed();
            setApproving(null);
            void updateCachedConnection(
              qc,
              BUSINESS_LINKS_KEY,
              approved.id,
              approvalFields(approved),
            );
          }}
          onSwitchedOff={() => {
            // The server said the owner switched the link off, so its row
            // loses Approve even when the refresh fails.
            focus.landed();
            void updateCachedConnection(qc, BUSINESS_LINKS_KEY, approving.id, {
              status: "disconnected",
            });
            void refresh();
          }}
        />
      )}
      {checkingBot && (
        <CheckedBotDialog bot={bot} onClose={() => setCheckingBot(false)} />
      )}
      {guiding && (
        <TelegramOwnerGuide
          username={bot.channelLabel}
          onClose={() => setGuiding(false)}
        />
      )}
      {planning && (
        <ConversationHandlingDialog
          account={planning}
          onClose={() => setPlanning(null)}
        />
      )}
      {changing && (
        <BusinessVisibilityDialog
          teams={teams}
          readerTeamId={changing.readerTeamId}
          owner={changing.ownerLabel}
          mailVisibility={changing.mailVisibility}
          patch={async (mail_visibility, readerTeamId) => {
            const changed = unwrap(
              await api.PATCH(
                "/channel-connections/telegram-business/{id}/visibility",
                {
                  params: { path: { id: changing.id } },
                  body: { mail_visibility, confirm: true, readerTeamId },
                },
              ),
            );
            void updateCachedConnection(
              qc,
              BUSINESS_LINKS_KEY,
              changed.id,
              readerFields(changed, readerTeamId),
            );
          }}
          onClose={() => setChanging(null)}
          onDone={() => setChanging(null)}
        />
      )}
      <ConfirmModal
        open={disconnecting !== null}
        onClose={closeDisconnect}
        returnFocusTo={focus.target}
        title={t("connectors.tgbiz.disconnectTitle", { owner })}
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
        <p>{t("connectors.tgbiz.disconnectBody")}</p>
      </ConfirmModal>
    </>
  );
}
