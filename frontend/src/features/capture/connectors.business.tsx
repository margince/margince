// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type QueryKey,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { MessageCircle } from "lucide-react";
import { useState } from "react";
import { api } from "../../api/client";
import { isTeam, VISIBILITY_LABEL } from "../../components/readerteam";
import { RosterFailedLine, useRoster } from "../../components/roster";
import { Button, EmptyState } from "../../design-system/atoms";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { ErrorLine } from "../../design-system/errorline";
import { OverflowMenu } from "../../design-system/overflowmenu";
import { Panel, PanelBody, PanelIntro } from "../../design-system/panel";
import { ProviderList, ProviderRow } from "../../design-system/providerrow";
import { QueryStates } from "../../design-system/querystates";
import { formatDateTime, formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { labelFor } from "../../lib/labelfor";
import { problemMessageOf, unwrap } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import { AddChannelDialog } from "./connectors.addchannel";
import type { CustomerChannel } from "./connectors.addchannel.model";
import {
  type BusinessAccount,
  type BusinessProvider,
  businessAccountsKey,
  businessRefusalCopy,
  businessTitles,
  disconnectBusinessAccount,
  listBusinessAccounts,
} from "./connectors.businessapi";
import { BusinessCaptureSwitch } from "./connectors.businesscapture";
import {
  BusinessCredentialsDialog,
  BusinessReadersDialog,
} from "./connectors.businessdialogs";
import {
  businessAccountProgress,
  businessAccountState,
  deliveriesRefused,
  refusalReason,
} from "./connectors.businesshealth";
import { BusinessSetupDialog } from "./connectors.businesssetup";
import { WhatsAppCheckDialog } from "./connectors.whatsappsetup";
import { WhatsAppSignupLanding } from "./connectors.whatsappsignup";

// The panel's Connect opens the same guided steps as Add customer channel,
// so a provider's setup has one order and one set of instructions.
const PROVIDER_CHANNEL: Readonly<Record<BusinessProvider, CustomerChannel>> = {
  whatsapp: "whatsapp",
  "zalo-oa": "zalo",
};
export function BusinessAccountsPanel({
  provider,
}: Readonly<{ provider: BusinessProvider }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const qc = useQueryClient();
  const canConnect = useCanWrite("channel_connection", "create");
  const canChange = useCanWrite("channel_connection", "update");
  const canDisconnect = useCanWrite("channel_connection", "delete");
  const allowed = canChange;
  const now = useNow(60_000);
  const queryKey = businessAccountsKey(provider);
  const query = useQuery({
    queryKey,
    enabled: allowed,
    refetchInterval: 15000,
    queryFn: () => listBusinessAccounts(provider),
  });
  const roster = useRoster("team", allowed);
  const teams = (roster.data ?? []).filter(isTeam);
  const [connecting, setConnecting] = useState(false);
  const retry = useMutation({
    mutationFn: async (id: string) =>
      unwrap(
        await api.POST("/channel-connections/{id}/retry", {
          params: { path: { id } },
        }),
      ),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey });
    },
  });
  const [settingUp, setSettingUp] = useState<BusinessAccount | null>(null);
  const [replacing, setReplacing] = useState<BusinessAccount | null>(null);
  const [changing, setChanging] = useState<BusinessAccount | null>(null);
  const [disconnecting, setDisconnecting] = useState<BusinessAccount | null>(
    null,
  );
  const disconnect = useMutation({
    mutationFn: (account: BusinessAccount) =>
      disconnectBusinessAccount(provider, account.id),
    onSuccess: async () => {
      setDisconnecting(null);

      await qc.invalidateQueries({ queryKey });
    },
  });
  const checkable = provider === "whatsapp";
  const refresh = () => {
    void qc.invalidateQueries({ queryKey });
  };
  if (!allowed) return null;
  return (
    <Panel
      title={t(businessTitles[provider])}
      actions={
        canConnect && query.isSuccess && !query.data.notConfigured ? (
          <Button aria-haspopup="dialog" onClick={() => setConnecting(true)}>
            {t("connectors.business.connect")}
          </Button>
        ) : undefined
      }
    >
      <PanelBody>
        <PanelIntro>{t("connectors.business.intro")}</PanelIntro>
        <QueryStates query={query} pendingLabel={t(businessTitles[provider])}>
          {query.data?.notConfigured && (
            <EmptyState
              plate
              title={t("connectors.telegramNotConfiguredTitle")}
            >
              {t("connectors.telegramNotConfigured")}
            </EmptyState>
          )}
          {query.isSuccess &&
            !query.data.notConfigured &&
            query.data.data.length === 0 && (
              <EmptyState>{t("connectors.business.empty")}</EmptyState>
            )}
          <ProviderList>
            {(query.data?.data ?? []).map((account) => {
              const canManage =
                canChange &&
                ["connected", "reauth_required"].includes(account.status);
              return (
                <BusinessAccountRow
                  key={account.id}
                  account={account}
                  now={now}
                  captureQuery={canManage ? queryKey : undefined}
                  onSetup={() => setSettingUp(account)}
                  checkable={checkable}
                  refusalCopy={businessRefusalCopy[provider]}
                  canManage={canManage}
                  onRetry={
                    canManage && account.captureEnabled !== false
                      ? () => retry.mutate(account.id)
                      : undefined
                  }
                  retrying={retry.isPending && retry.variables === account.id}
                  onCredentials={
                    canManage ? () => setReplacing(account) : undefined
                  }
                  teamName={
                    teams.find((team) => team.id === account.readerTeamId)
                      ?.name ?? t("sharedMailboxes.unknownTeam")
                  }
                  onReaders={canManage ? () => setChanging(account) : undefined}
                  onDisconnect={
                    canDisconnect && account.status !== "disconnected"
                      ? () => {
                          disconnect.reset();
                          setDisconnecting(account);
                        }
                      : undefined
                  }
                />
              );
            })}
          </ProviderList>
        </QueryStates>
        <RosterFailedLine kind="team" roster={roster} />
      </PanelBody>
      {retry.isError && (
        <PanelBody>
          <ErrorLine error={retry.error} />
        </PanelBody>
      )}
      {retry.data && (
        <PanelBody>
          {plural("connectors.business.retryResult", retry.data.retried, {
            count: formatNumber(retry.data.retried, locale),
          })}
        </PanelBody>
      )}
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
      {connecting && (
        <AddChannelDialog
          startWith={PROVIDER_CHANNEL[provider]}
          onClose={() => {
            setConnecting(false);
            refresh();
          }}
        />
      )}
      <WhatsAppSignupLanding
        provider={provider}
        teams={teams}
        onDone={refresh}
      />
      {changing && (
        <BusinessReadersDialog
          teams={teams}
          provider={provider}
          account={changing}
          onClose={() => setChanging(null)}
          onDone={() => {
            setChanging(null);
            refresh();
          }}
        />
      )}
      <ConfirmModal
        open={disconnecting !== null}
        onClose={() => setDisconnecting(null)}
        title={t("connectors.business.disconnectTitle", {
          name: disconnecting?.name ?? "",
        })}
        confirmLabel={t("connectors.disconnect")}
        confirmVariant="danger"
        pending={disconnect.isPending}
        error={
          disconnect.isError ? problemMessageOf(disconnect.error, t) : null
        }
        onConfirm={() => {
          if (disconnecting) disconnect.mutate(disconnecting);
        }}
      >
        <p>{t("connectors.business.disconnectHelp")}</p>
      </ConfirmModal>
    </Panel>
  );
}

function BusinessAccountRow({
  account,
  now,
  captureQuery,
  teamName,
  onReaders,
  onDisconnect,
  onSetup,
  checkable,
  refusalCopy,
  canManage,
  onRetry,
  retrying,
  onCredentials,
}: Readonly<{
  account: BusinessAccount;
  /** The panel's clock, so one timer serves every row. */
  now: number;
  captureQuery?: QueryKey;
  teamName: string;
  onReaders?: () => void;
  onDisconnect?: () => void;
  onSetup: () => void;
  /** The provider offers Check setup, which asks Meta about the number again. */
  checkable: boolean;
  refusalCopy: (typeof businessRefusalCopy)[BusinessProvider];
  canManage: boolean;
  onRetry?: () => void;
  retrying: boolean;
  onCredentials?: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const plural = usePlural();
  const date = (instant: string) => formatDateTime(instant, locale, zone);
  const health = {
    now,
    refusal: refusalReason(
      account,
      refusalCopy,
      plural,
      (count) => formatNumber(count, locale),
      date,
    ),
  };
  const status = businessAccountState(account, health);
  const credentialsFirst = onCredentials && deliveriesRefused(account);
  const [checking, setChecking] = useState(false);
  return (
    <ProviderRow
      mark={<MessageCircle />}
      name={account.name}
      status={{ tone: status.tone, label: t(status.label) }}
      facts={t("sharedMailboxes.readBy", {
        team: teamName,
        visibility: t(
          labelFor(VISIBILITY_LABEL, account.mailVisibility ?? "held"),
        ),
      })}
      reason={businessAccountProgress(account, t, date, health)}
      action={
        credentialsFirst ? (
          <Button aria-haspopup="dialog" onClick={onCredentials}>
            {t("connectors.business.replaceCredentials")}
          </Button>
        ) : onReaders ? (
          <Button aria-haspopup="dialog" onClick={onReaders}>
            {t("connectors.tgbiz.changeReaders")}
          </Button>
        ) : undefined
      }
      menu={
        <OverflowMenu label={t("table.rowActions", { name: account.name })}>
          <Button aria-haspopup="dialog" onClick={onSetup}>
            {t("connectors.business.setup")}
          </Button>
          {checkable && canManage && (
            <Button aria-haspopup="dialog" onClick={() => setChecking(true)}>
              {t("connectors.whatsapp.checkSetup")}
            </Button>
          )}
          {onRetry && (
            <Button pending={retrying} onClick={onRetry}>
              {t("connectors.business.retryEvents")}
            </Button>
          )}
          {credentialsFirst && onReaders && (
            <Button aria-haspopup="dialog" onClick={onReaders}>
              {t("connectors.tgbiz.changeReaders")}
            </Button>
          )}
          {onCredentials && !credentialsFirst && (
            <Button aria-haspopup="dialog" onClick={onCredentials}>
              {t("connectors.business.replaceCredentials")}
            </Button>
          )}
          {onDisconnect && (
            <Button aria-haspopup="dialog" onClick={onDisconnect}>
              {t("connectors.disconnect")}
            </Button>
          )}
        </OverflowMenu>
      }
    >
      {checking && (
        <WhatsAppCheckDialog
          account={account}
          onClose={() => setChecking(false)}
        />
      )}
      {captureQuery && (
        <BusinessCaptureSwitch
          id={account.id}
          enabled={account.captureEnabled !== false}
          queryKey={captureQuery}
        />
      )}
    </ProviderRow>
  );
}
