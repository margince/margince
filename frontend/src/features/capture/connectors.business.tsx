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
import { useLocale, usePlural, useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { labelFor } from "../../lib/labelfor";
import { useOAuthApp } from "../../lib/oauth-app";
import { problemMessageOf, unwrap } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import {
  type BusinessAccount,
  type BusinessProvider,
  businessTitles,
  disconnectBusinessAccount,
  listBusinessAccounts,
} from "./connectors.businessapi";
import { BusinessCaptureSwitch } from "./connectors.businesscapture";
import {
  BusinessCredentialsDialog,
  BusinessReadersDialog,
  ConnectBusinessDialog,
} from "./connectors.businessdialogs";
import {
  businessAccountProgress,
  businessAccountState,
} from "./connectors.businesshealth";
import { BusinessSetupDialog } from "./connectors.businesssetup";
import { WhatsAppCheckDialog } from "./connectors.whatsappsetup";
import {
  useSignupLanding,
  WhatsAppSignupFinish,
  WhatsAppSignupStart,
} from "./connectors.whatsappsignup";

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
  const queryKey = ["business-accounts", provider];
  const query = useQuery({
    queryKey,
    enabled: allowed,
    refetchInterval: 15000,
    queryFn: () => listBusinessAccounts(provider),
  });
  const roster = useRoster("team", allowed);
  const teams = (roster.data ?? []).filter(isTeam);
  const [connecting, setConnecting] = useState(false);
  const [signingUp, setSigningUp] = useState(false);
  const landing = useSignupLanding();
  const metaApp = useOAuthApp("meta");
  // Embedded Signup needs the Meta app with its configuration id.
  const signup =
    provider === "whatsapp" &&
    canConnect &&
    Boolean(metaApp.data?.configured && metaApp.data.config_id);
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
          <>
            {signup && (
              <Button aria-haspopup="dialog" onClick={() => setSigningUp(true)}>
                {t("connectors.whatsapp.signup")}
              </Button>
            )}
            <Button aria-haspopup="dialog" onClick={() => setConnecting(true)}>
              {t("connectors.business.connect")}
            </Button>
          </>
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
                  captureQuery={canManage ? queryKey : undefined}
                  onSetup={() => setSettingUp(account)}
                  checkable={checkable}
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
        <ConnectBusinessDialog
          provider={provider}
          teams={teams}
          onClose={() => {
            setConnecting(false);
            refresh();
          }}
          onDone={() => {
            setConnecting(false);
            refresh();
          }}
        />
      )}
      {signingUp && <WhatsAppSignupStart onClose={() => setSigningUp(false)} />}
      {provider === "whatsapp" && canConnect && landing && (
        <WhatsAppSignupFinish
          landing={landing}
          teams={teams}
          onDone={refresh}
        />
      )}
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
  captureQuery,
  teamName,
  onReaders,
  onDisconnect,
  onSetup,
  checkable,
  canManage,
  onRetry,
  retrying,
  onCredentials,
}: Readonly<{
  account: BusinessAccount;
  captureQuery?: QueryKey;
  teamName: string;
  onReaders?: () => void;
  onDisconnect?: () => void;
  onSetup: () => void;
  /** The provider offers Check setup, which asks Meta about the number again. */
  checkable: boolean;
  canManage: boolean;
  onRetry?: () => void;
  retrying: boolean;
  onCredentials?: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const status = businessAccountState(account);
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
      reason={businessAccountProgress(account, t, (instant) =>
        formatDateTime(instant, locale, zone),
      )}
      action={
        onReaders ? (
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
          {onCredentials && (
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
