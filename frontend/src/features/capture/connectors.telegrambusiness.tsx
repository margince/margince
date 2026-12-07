// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Briefcase } from "lucide-react";
import { useId, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { isTeam, VISIBILITY_LABEL } from "../../components/readerteam";
import { RosterFailedLine, useRoster } from "../../components/roster";
import { Button, EmptyState } from "../../design-system/atoms";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { ErrorLine } from "../../design-system/errorline";
import { OverflowMenu } from "../../design-system/overflowmenu";
import { Panel, PanelBody, PanelIntro } from "../../design-system/panel";
import { ProviderList, ProviderRow } from "../../design-system/providerrow";
import { QueryStates } from "../../design-system/querystates";
import { formatDate, formatDateTime, formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { labelFor } from "../../lib/labelfor";
import { problemMessageOf, throwProblem, unwrap } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import { BusinessCaptureSwitch } from "./connectors.businesscapture";
import {
  businessAccountProgress,
  businessAccountState,
} from "./connectors.businesshealth";
import { TelegramOwnerSteps } from "./connectors.businesssetup";
import { botStopped, useChannelConnections } from "./connectors.telegram";
import {
  ApproveBusinessDialog,
  BusinessVisibilityDialog,
} from "./connectors.telegrambusiness.dialogs";
import "./connectors.css";

// The Telegram Business accounts whose owners linked the workspace's bot inside
// Telegram. A link waits here until an admin approves it as a company account;
// nothing from it is stored before that. It sits under the bot panel because a
// link can only exist while that bot is connected.

type BusinessConnection = components["schemas"]["TelegramBusinessConnection"];

const LIST_KEY = ["telegram-business-connections"] as const;

/** The linked accounts, read again on `interval` while a link may arrive. */
export function useBusinessConnections(enabled: boolean, interval = 15000) {
  return useQuery({
    queryKey: LIST_KEY,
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

function BusinessRow({
  connection,
  now,
  teamName,
  stopped,
  onApprove,
  onVisibility,
  onDisconnect,
  onRetry,
}: Readonly<{
  connection: BusinessConnection;
  teamName: string;
  /** The panel's clock, so one timer serves every row. */
  now: number;
  /** The bot that carries this account is not polling. */
  stopped: boolean;
  onApprove?: () => void;
  onVisibility?: () => void;
  onDisconnect?: () => void;
  onRetry?: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const health = { now, botStopped: stopped };
  const status = businessAccountState(connection, health);
  const approve = connection.status === "pending_approval" && onApprove;
  const readBy = readers(connection, teamName, t);
  const changeReaders =
    connection.status === "connected" &&
    connection.readerTeamId &&
    onVisibility;
  return (
    <div data-testid="telegram-business-connection">
      <ProviderRow
        mark={<Briefcase />}
        name={connection.ownerLabel}
        status={{ tone: status.tone, label: t(status.label) }}
        facts={
          <>
            {t("connectors.tgbiz.linked", {
              date: formatDate(connection.connectedAt, locale, zone),
            })}
            {connection.approvedAt
              ? ` · ${t("connectors.tgbiz.approvedOn", {
                  date: formatDate(connection.approvedAt, locale, zone),
                })}`
              : null}
            {readBy ? ` · ${readBy}` : null}
          </>
        }
        reason={businessAccountProgress(
          connection,
          t,
          (instant) => formatDateTime(instant, locale, zone),
          health,
        )}
        action={
          approve ? (
            <Button aria-haspopup="dialog" onClick={onApprove}>
              {t("connectors.tgbiz.approve")}
            </Button>
          ) : changeReaders ? (
            <Button aria-haspopup="dialog" onClick={onVisibility}>
              {t("connectors.tgbiz.changeReaders")}
            </Button>
          ) : undefined
        }
        menu={
          (onDisconnect || onRetry) && (
            <OverflowMenu
              label={t("table.rowActions", { name: connection.ownerLabel })}
            >
              {onRetry && (
                <Button onClick={onRetry}>
                  {t("connectors.business.retryEvents")}
                </Button>
              )}
              {onDisconnect && (
                <Button aria-haspopup="dialog" onClick={onDisconnect}>
                  {t("connectors.disconnect")}
                </Button>
              )}
            </OverflowMenu>
          )
        }
      >
        {connection.status === "connected" && (
          <BusinessCaptureSwitch
            id={connection.id}
            enabled={connection.captureEnabled !== false}
            queryKey={LIST_KEY}
          />
        )}
      </ProviderRow>
    </div>
  );
}

// The panel withdraws itself unless a Telegram bot is connected and the reader
// holds update: the list answers 403 to anyone without it, delete or not.
export function TelegramBusinessPanel() {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const qc = useQueryClient();
  const canApprove = useCanWrite("channel_connection", "update");
  const canDisconnect = useCanWrite("channel_connection", "delete");
  const now = useNow(60_000);
  const bots = useChannelConnections();
  const bot = bots.data?.data.find(
    (connection) => connection.provider === "telegram",
  );
  const allowed = canApprove;
  const query = useBusinessConnections(Boolean(bot) && allowed);
  const roster = useRoster("team", Boolean(bot) && allowed);
  const teams = (roster.data ?? []).filter(isTeam);
  const teamName = (id: string | null | undefined) =>
    teams.find((team) => team.id === id)?.name ??
    t("sharedMailboxes.unknownTeam");
  const titleId = useId();
  const [approving, setApproving] = useState<BusinessConnection | null>(null);
  const [changing, setChanging] = useState<BusinessConnection | null>(null);
  const [disconnecting, setDisconnecting] = useState<BusinessConnection | null>(
    null,
  );

  const refresh = () => qc.invalidateQueries({ queryKey: LIST_KEY });
  const retry = useMutation({
    mutationFn: async (id: string) =>
      unwrap(
        await api.POST("/channel-connections/{id}/retry", {
          params: { path: { id } },
        }),
      ),
    onSuccess: () => {
      void refresh();
    },
  });
  const disconnect = useMutation({
    mutationFn: async (connection: BusinessConnection) => {
      unwrap(
        await api.DELETE("/channel-connections/telegram-business/{id}", {
          params: { path: { id: connection.id } },
        }),
      );
    },
    onSuccess: () => {
      setDisconnecting(null);
      void refresh();
    },
  });

  if (!bot || !allowed) {
    return null;
  }
  const connections = query.data ?? [];
  const closeDisconnect = () => {
    setDisconnecting(null);
    disconnect.reset();
  };
  const owner = disconnecting?.ownerLabel ?? "";
  return (
    <Panel
      title={
        <span id={titleId} tabIndex={-1}>
          {t("connectors.tgbiz.title")}
        </span>
      }
    >
      <PanelBody className="form-stack">
        <PanelIntro>{t("connectors.tgbiz.intro")}</PanelIntro>
        <QueryStates query={query} pendingLabel={t("connectors.tgbiz.title")}>
          {query.isSuccess && connections.length === 0 && (
            <EmptyState plate title={t("connectors.tgbiz.emptyTitle")}>
              {t("connectors.tgbiz.emptyNote")}
            </EmptyState>
          )}
          {connections.length > 0 && (
            <ProviderList>
              {connections.map((connection) => (
                <BusinessRow
                  key={connection.id}
                  connection={connection}
                  now={now}
                  stopped={botStopped(bot.status)}
                  onRetry={
                    canApprove &&
                    connection.status === "connected" &&
                    connection.captureEnabled !== false &&
                    !retry.isPending
                      ? () => retry.mutate(connection.id)
                      : undefined
                  }
                  teamName={teamName(connection.readerTeamId)}
                  onApprove={
                    canApprove ? () => setApproving(connection) : undefined
                  }
                  onVisibility={
                    canApprove ? () => setChanging(connection) : undefined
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
        {retry.isError && <ErrorLine error={retry.error} />}
        {retry.data && (
          <p>
            {plural("connectors.business.retryResult", retry.data.retried, {
              count: formatNumber(retry.data.retried, locale),
            })}
          </p>
        )}
        <RosterFailedLine kind="team" roster={roster} />
      </PanelBody>
      {/* The accounts come first; how an owner links one follows in a body of its own. */}
      <PanelBody className="form-stack">
        <p className="t-caption">{t("connectors.tgbiz.businessModeFirst")}</p>
        <TelegramOwnerSteps username={bot.channelLabel} />
        <p className="t-caption">{t("connectors.tgbiz.afterLink")}</p>
      </PanelBody>
      {approving && (
        <ApproveBusinessDialog
          connection={approving}
          teams={teams}
          onClose={() => setApproving(null)}
          onDone={() => {
            setApproving(null);
            void refresh();
          }}
          onSwitchedOff={() => void refresh()}
        />
      )}
      {changing && (
        <BusinessVisibilityDialog
          teams={teams}
          readerTeamId={changing.readerTeamId}
          owner={changing.ownerLabel}
          mailVisibility={changing.mailVisibility}
          patch={async (mail_visibility, readerTeamId) =>
            unwrap(
              await api.PATCH(
                "/channel-connections/telegram-business/{id}/visibility",
                {
                  params: { path: { id: changing.id } },
                  body: { mail_visibility, confirm: true, readerTeamId },
                },
              ),
            )
          }
          onClose={() => setChanging(null)}
          onDone={() => {
            setChanging(null);
            void refresh();
          }}
        />
      )}
      <ConfirmModal
        open={disconnecting !== null}
        onClose={closeDisconnect}
        returnFocusTo={() => document.getElementById(titleId)}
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
    </Panel>
  );
}
