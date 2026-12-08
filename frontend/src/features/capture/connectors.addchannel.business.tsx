// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { isTeam } from "../../components/readerteam";
import { RosterFailedLine, useRoster } from "../../components/roster";
import { Button } from "../../design-system/atoms";
import { Checklist, ChecklistStep } from "../../design-system/checklist";
import { ErrorLine } from "../../design-system/errorline";
import { formatDateTime } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { useViewerZone } from "../../lib/viewerzone";
import type { FlowPlace } from "./connectors.addchannel.address";
import { accountArrival } from "./connectors.addchannel.model";
import {
  ArrivalSteps,
  StepActions,
  type StepNav,
  useBaseline,
} from "./connectors.addchannel.parts";
import {
  type BusinessProvider,
  businessAccountsKey,
  type CreatedBusinessAccount,
  useBusinessAccounts,
} from "./connectors.businessapi";
import { ConnectBusinessDialog } from "./connectors.businessdialogs";
import { businessAccountProgress } from "./connectors.businesshealth";
import {
  httpsWebhook,
  PROVIDER_LINKS,
  SetupValue,
  StepLinks,
  ZALO_APP_LINKS,
  ZaloWebhookSteps,
} from "./connectors.businesssetup";

const LISTEN_MS = 5000;

/** The existing connect dialog of a provider, opened from a step. The new
 *  account's id goes to the address through `onConnected`; what only the
 *  connect answers, such as the verify token, is kept here while it lasts. */
export function useConnectDialog(
  provider: BusinessProvider,
  onConnected: (id: string) => void,
) {
  const qc = useQueryClient();
  const roster = useRoster("team", true);
  const teams = (roster.data ?? []).filter(isTeam);
  const [open, setOpen] = useState(false);
  const [created, setCreated] = useState<CreatedBusinessAccount | null>(null);
  const keep = (account: CreatedBusinessAccount) => {
    setCreated(account);
    void qc.invalidateQueries({ queryKey: businessAccountsKey(provider) });
    onConnected(account.id);
  };
  const dialog = open && (
    <ConnectBusinessDialog
      provider={provider}
      teams={teams}
      onClose={() => setOpen(false)}
      onCreated={(account) => {
        setOpen(false);
        keep(account);
      }}
    />
  );
  return { roster, teams, created, keep, open: () => setOpen(true), dialog };
}

/** The account the address names, once the provider's list has it. A list
 *  read without it means the account went, and the steps start again. */
export function useFlowAccount(
  provider: BusinessProvider,
  id: string | undefined,
  listening: boolean,
) {
  const list = useBusinessAccounts(provider, {
    refetchInterval: listening ? LISTEN_MS : undefined,
  });
  const row = id
    ? list.data?.data.find((account) => account.id === id)
    : undefined;
  return { list, row, gone: Boolean(id) && list.isSuccess && !row };
}

/** An instant a provider's check reached Margince, as the reader reads time. */
export function useStepTime() {
  const { locale } = useLocale();
  const zone = useViewerZone();
  return (instant: string) => formatDateTime(instant, locale, zone);
}

/** Zalo's own order: the app and its domain, the webhook, which makes Zalo
 *  show the OA secret key, then the tokens and the values, then a test. */
export function ZaloFlow({
  step,
  place,
  nav,
}: Readonly<{ step: number; place: FlowPlace; nav: StepNav }>) {
  const t = useT();
  const connect = useConnectDialog("zalo-oa", (id) => nav.connected(id));
  const { list, row, gone } = useFlowAccount(
    "zalo-oa",
    place.account,
    step === 1,
  );
  const created =
    connect.created?.id === place.account ? connect.created : undefined;
  // The account just created stays until a read names it, which may come later.
  const id = gone && !created ? undefined : place.account;
  const webhookUrl = list.data?.webhookUrl;
  let body = null;
  if (step === 0) {
    body = (
      <>
        <ZaloAppSteps webhookUrl={webhookUrl} loaded={list.isSuccess} />
        <ErrorLine error={list.isError && list.error} />
        <StepActions nav={nav} />
      </>
    );
  } else if (step === 1) {
    body = (
      <>
        <ZaloWebhookSteps
          webhookUrl={webhookUrl}
          loaded={list.isSuccess}
          last={
            <ChecklistStep
              state="open"
              title={t("addChannel.zalo.secretKey")}
              caption={t("addChannel.zalo.secretKeyHelp")}
            />
          }
        />
        <WebhookReached
          loaded={list.isSuccess}
          reachedAt={list.data?.webhookReachedAt}
        />
        <ErrorLine error={list.isError && list.error} />
        <StepActions nav={nav} />
      </>
    );
  } else if (step === 2 || !id) {
    body = (
      <>
        {id ? (
          <ZaloValuesChecked
            officialAccount={created?.officialAccount ?? row?.name}
          />
        ) : (
          <ZaloConnectSteps onEnter={connect.open} />
        )}
        <RosterFailedLine kind="team" roster={connect.roster} />
        <StepActions
          nav={nav}
          waitFor={id ? undefined : t("addChannel.zalo.connectFirst")}
        />
      </>
    );
  } else {
    body = (
      <AccountFirstMessage
        provider="zalo-oa"
        id={id}
        nav={nav}
        send={(name) => t("addChannel.zalo.send", { name })}
      />
    );
  }
  return (
    <>
      {body}
      {connect.dialog}
    </>
  );
}

/** What the connect proved with Zalo: the tokens renew, and the Official
 *  Account they open, so an admin of several sees which one was pasted. */
export function ZaloValuesChecked({
  officialAccount,
}: Readonly<{ officialAccount?: string }>) {
  const t = useT();
  return (
    <Checklist label={t("addChannel.step.connect")}>
      <ChecklistStep
        state="done"
        title={t("addChannel.zalo.accepted")}
        caption={t("addChannel.zalo.acceptedHelp")}
      />
      {officialAccount && (
        <ChecklistStep
          state="done"
          title={t("addChannel.zalo.account", { name: officialAccount })}
          caption={t("addChannel.zalo.accountHelp")}
        />
      )}
    </Checklist>
  );
}

/** The app and its domain. Zalo refuses the webhook URL until the domain
 *  that serves it is verified. */
function ZaloAppSteps({
  webhookUrl,
  loaded,
}: Readonly<{ webhookUrl?: string; loaded: boolean }>) {
  const t = useT();
  const https = httpsWebhook(webhookUrl);
  return (
    <Checklist>
      <ChecklistStep
        state="open"
        title={t("addChannel.zalo.consoleCreate")}
        caption={t("addChannel.zalo.consoleCreateHelp")}
      >
        <StepLinks links={ZALO_APP_LINKS} />
      </ChecklistStep>
      <ChecklistStep
        state="open"
        title={t("addChannel.zalo.consoleDomain")}
        caption={t("addChannel.zalo.consoleDomainHelp")}
      >
        <SetupValue
          hideLabel
          label={t("addChannel.zalo.domain")}
          copy={t("addChannel.zalo.copyDomain")}
          value={https && new URL(https).host}
          fallback={
            loaded && (
              <p className="t-caption">
                {t("connectors.business.publicUrlMissing")}
              </p>
            )
          }
        />
      </ChecklistStep>
    </Checklist>
  );
}

/** The token pair, then the values. The refresh token is single use, so it
 *  is fetched right before the connect spends it. */
function ZaloConnectSteps({ onEnter }: Readonly<{ onEnter: () => void }>) {
  const t = useT();
  return (
    <Checklist>
      <ChecklistStep
        state="open"
        title={t("addChannel.zalo.consoleTokens")}
        caption={t("addChannel.zalo.console3")}
      >
        <StepLinks
          links={[
            {
              href: PROVIDER_LINKS.zaloApiExplorer,
              label: "addChannel.zalo.explorerLink",
            },
            {
              href: PROVIDER_LINKS.zaloTokenGuide,
              label: "addChannel.zalo.tokenGuide",
            },
          ]}
        />
      </ChecklistStep>
      <ChecklistStep
        state="open"
        title={t("addChannel.zalo.enterStep")}
        caption={t("addChannel.zalo.valuesHelp")}
      >
        <div>
          <Button aria-haspopup="dialog" onClick={onEnter}>
            {t("addChannel.zalo.enter")}
          </Button>
        </div>
      </ChecklistStep>
    </Checklist>
  );
}

/** Waits on the account's own receipt and filing times. */
export function AccountFirstMessage({
  provider,
  id,
  nav,
  send,
}: Readonly<{
  provider: BusinessProvider;
  id: string;
  nav: StepNav;
  send: (name: string) => string;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const query = useBusinessAccounts(provider, { refetchInterval: LISTEN_MS });
  const account = query.data?.data.find((row) => row.id === id);
  const baseline = useBaseline(
    account !== undefined,
    () => account?.lastReceivedAt ?? null,
  );
  const arrival = accountArrival(account, baseline);
  return (
    <>
      <ArrivalSteps
        arrival={arrival}
        send={send(account?.name ?? "")}
        failure={
          account &&
          businessAccountProgress(
            account,
            t,
            (instant) => formatDateTime(instant, locale, zone),
            { now },
          )
        }
      />
      <ErrorLine error={query.isError && query.error} />
      <StepActions
        nav={nav}
        waitFor={
          arrival.state === "filed" ? undefined : t("addChannel.waitMessage")
        }
      />
    </>
  );
}

/**
 * Ticked once an unsigned check reached the webhook after this step opened.
 * The URL serves every Official Account, so an older check may be another
 * setup's: only a newer one than the step's start counts.
 */
function WebhookReached({
  loaded,
  reachedAt,
}: Readonly<{ loaded: boolean; reachedAt?: string | null }>) {
  const baseline = useBaseline(loaded, () => reachedAt ?? null);
  const fresh = baseline !== undefined && reachedAt && reachedAt !== baseline;
  return <ZaloReachLine reachedAt={fresh ? reachedAt : undefined} />;
}

/** Whether Zalo's check reached the webhook, as one live line. */
export function ZaloReachLine({ reachedAt }: Readonly<{ reachedAt?: string }>) {
  const t = useT();
  const time = useStepTime();
  return (
    <div aria-live="polite">
      <Checklist label={t("addChannel.step.webhook")}>
        {reachedAt ? (
          <ChecklistStep
            state="done"
            title={t("addChannel.zalo.reached", { time: time(reachedAt) })}
            caption={t("addChannel.zalo.reachedHelp")}
          />
        ) : (
          <ChecklistStep
            state="waiting"
            waitingLabel={t("addChannel.listening")}
            title={t("addChannel.zalo.waitReach")}
            caption={t("addChannel.zalo.waitReachHelp")}
          />
        )}
      </Checklist>
    </div>
  );
}
