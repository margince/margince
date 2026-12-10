// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useEffect, useState } from "react";
import { isTeam } from "../../components/readerteam";
import { RosterFailedLine, useRoster } from "../../components/roster";
import { Button } from "../../design-system/atoms";
import { Checklist, ChecklistStep } from "../../design-system/checklist";
import { ErrorLine } from "../../design-system/errorline";
import { formatDateTime } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useViewerZone } from "../../lib/viewerzone";
import {
  type FlowPlace,
  NOTHING_SINCE,
  useFlowAddress,
} from "./connectors.addchannel.address";
import {
  accountArrival,
  type ConnectedVia,
  type EchoStart,
  replyEcho,
} from "./connectors.addchannel.model";
import {
  AccountRecheck,
  ArrivalSteps,
  ReplyEchoStep,
  StepActions,
  type StepNav,
  useBaseline,
  useNamedGone,
  type WebhookCheckCopy,
  WebhookCheckStep,
} from "./connectors.addchannel.parts";
import {
  type BusinessAccount,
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
  type ProviderLink,
  SetupValue,
  StepLinks,
  ZALO_APP_LINKS,
  ZaloWebhookSteps,
} from "./connectors.businesssetup";
import { useZaloCheck, ZaloSetupChecked } from "./connectors.zalocheck";
import { ZaloDomainFileStep } from "./connectors.zalodomain";

const LISTEN_MS = 5000;

/** The existing connect dialog of a provider, opened from a step. The new
 *  account's id goes to the address through `onConnected`; what only the
 *  connect answers, such as the verify token, is kept here while it lasts. */
export function useConnectDialog(
  provider: BusinessProvider,
  onConnected: (id: string, via?: ConnectedVia) => void,
) {
  const qc = useQueryClient();
  const roster = useRoster("team", true);
  const teams = (roster.data ?? []).filter(isTeam);
  const [open, setOpen] = useState(false);
  const [created, setCreated] = useState<CreatedBusinessAccount | null>(null);
  const keep = (account: CreatedBusinessAccount, via?: ConnectedVia) => {
    setCreated(account);
    void qc.invalidateQueries({ queryKey: businessAccountsKey(provider) });
    onConnected(account.id, via);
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

/** The account the address names, once the provider's list has it. The one
 *  this flow just created stays until a read names it, which may come later.
 *  A read without it means it went (see `useNamedGone`), and `onGone` runs. */
export function useFlowAccount(
  provider: BusinessProvider,
  flow: Readonly<{
    id: string | undefined;
    listening: boolean;
    created: CreatedBusinessAccount | null;
    onGone: () => void;
  }>,
) {
  const list = useBusinessAccounts(provider, {
    refetchInterval: flow.listening ? LISTEN_MS : undefined,
  });
  const row = flow.id
    ? list.data?.data.find((account) => account.id === flow.id)
    : undefined;
  const created =
    flow.created?.id === flow.id ? (flow.created ?? undefined) : undefined;
  // Once a read has named the created account, a read without it means it went.
  const [listed, setListed] = useState<string>();
  if (row && listed !== row.id) setListed(row.id);
  const unlisted = created !== undefined && listed !== created.id;
  const gone = useNamedGone(list, flow.id, row !== undefined || unlisted);
  const { onGone } = flow;
  useEffect(() => {
    if (gone) onGone();
  }, [gone, onGone]);
  return { list, row, created, id: gone ? undefined : flow.id };
}

/** Zalo's own order: the app and its domain, the webhook, which makes Zalo
 *  show the OA secret key, then the tokens and the values, then a test. */
export function ZaloFlow({
  step,
  place,
  nav,
}: Readonly<{ step: number; place: FlowPlace; nav: StepNav }>) {
  const t = useT();
  const connect = useConnectDialog("zalo-oa", nav.connected);
  const { list, created, id } = useFlowAccount("zalo-oa", {
    id: place.account,
    listening: step === 1,
    created: connect.created,
    onGone: nav.lost,
  });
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
            <>
              <ChecklistStep
                state="open"
                title={t("addChannel.zalo.secretKey")}
                caption={t("addChannel.zalo.secretKeyHelp")}
              />
              <WebhookReached
                read={list.isSuccess && !list.data.webhookReachedUnread}
                reachedAt={list.data?.webhookReachedAt}
              />
            </>
          }
        />
        <ErrorLine error={list.isError && list.error} />
        <StepActions nav={nav} />
      </>
    );
  } else if (step === 2 || !id) {
    body = (
      <>
        <ZaloConnectStep
          id={id}
          auto={place.guide}
          created={created ? (created.officialAccount ?? false) : undefined}
          onEnter={connect.open}
          nav={nav}
        />
        <RosterFailedLine kind="team" roster={connect.roster} />
      </>
    );
  } else {
    body = (
      <AccountFirstMessage
        key={id}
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
/** The OA's values: entered here, what the connect just proved, or the
 *  account asked again when the flow reopened it. */
function ZaloConnectStep({
  id,
  auto,
  created,
  onEnter,
  nav,
}: Readonly<{
  id?: string;
  auto?: boolean;
  /** The OA the connect in this flow opened, once it did. */
  created?: string | false;
  onEnter: () => void;
  nav: StepNav;
}>) {
  const t = useT();
  const recheck = useZaloCheck();
  if (!id) {
    return (
      <>
        <ZaloConnectSteps onEnter={onEnter} />
        <StepActions nav={nav} waitFor={t("addChannel.zalo.connectFirst")} />
      </>
    );
  }
  if (created === undefined) {
    return (
      <AccountRecheck
        queryKey={["zalo-setup", id]}
        run={() => recheck(id)}
        auto={auto}
        facts={(setup) => <ZaloSetupChecked setup={setup} />}
        nav={nav}
      />
    );
  }
  return (
    <>
      <ZaloValuesChecked officialAccount={created || undefined} />
      <StepActions nav={nav} />
    </>
  );
}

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
 *  that serves it is verified, by the file Margince serves at its root. */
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
        {https && <ZaloDomainFileStep />}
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
  before,
}: Readonly<{
  provider: BusinessProvider;
  id: string;
  nav: StepNav;
  send: (name: string) => string;
  before?: ReactNode;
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
  const echoBaseline = useBaseline(
    account !== undefined,
    () => account?.lastEchoAt ?? null,
  );
  const current = accountArrival(account, baseline);
  // The reply asked for next is a delivery too, so the test message's line
  // keeps the arrival that filed it.
  const filed = useBaseline(current.state === "filed", () => current);
  const arrival = filed ?? current;
  const failure =
    account &&
    businessAccountProgress(
      account,
      t,
      (instant) => formatDateTime(instant, locale, zone),
      { now },
    );
  return (
    <>
      <ArrivalSteps
        arrival={arrival}
        before={before}
        after={
          filed?.state === "filed" && (
            <AppReply
              provider={provider}
              account={account}
              from={{ receivedAt: filed.at, echoAt: echoBaseline ?? null }}
              failure={failure}
            />
          )
        }
        send={send(account?.name ?? "")}
        failure={failure}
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

/** Where each provider's app reply is typed, and what stops it coming back. */
const ECHO_COPY: Readonly<
  Record<
    BusinessProvider,
    Readonly<{ ask: MessageKey; app: ProviderLink; missing: MessageKey }>
  >
> = {
  whatsapp: {
    ask: "addChannel.whatsapp.echoAsk",
    app: {
      href: PROVIDER_LINKS.whatsappWeb,
      label: "addChannel.whatsapp.echoAppLink",
    },
    missing: "addChannel.whatsapp.echoMissing",
  },
  "zalo-oa": {
    ask: "addChannel.zalo.echoAsk",
    app: {
      href: PROVIDER_LINKS.zaloOaChat,
      label: "addChannel.zalo.echoAppLink",
    },
    missing: "addChannel.zalo.echoMissing",
  },
};

const ECHO_TICK_MS = 10_000;

/** Waits for an echo newer than the account had when the step began. The
 *  wait is counted from when this line first showed, on the browser's own
 *  clock. */
function AppReply({
  provider,
  account,
  from,
  failure,
}: Readonly<{
  provider: BusinessProvider;
  account: BusinessAccount | undefined;
  from: EchoStart;
  failure?: string;
}>) {
  const t = useT();
  const now = useNow(ECHO_TICK_MS);
  const shown = useBaseline(true, () => now) ?? now;
  const copy = ECHO_COPY[provider];
  return (
    <ReplyEchoStep
      echo={replyEcho(account, from, now - shown)}
      ask={t(copy.ask)}
      app={<StepLinks links={[copy.app]} />}
      missing={t(copy.missing)}
      failure={failure}
    />
  );
}

export const ZALO_CHECK: WebhookCheckCopy = {
  done: "addChannel.zalo.reached",
  doneHelp: "addChannel.zalo.reachedHelp",
  waiting: "addChannel.zalo.waitReach",
  waitingHelp: "addChannel.zalo.waitReachHelp",
};

/**
 * Ticked once a check reached the webhook after this step opened. The URL
 * serves every Official Account, so an older check may be another setup's:
 * only one other than the step's first read counts. That read is kept in the
 * address, so a close and reopen does not take a newer check as the start.
 * `read` is false until a list answered with the moment readable. A moment
 * that was there all along then never counts as new once it reads again.
 */
function WebhookReached({
  read,
  reachedAt,
}: Readonly<{ read: boolean; reachedAt?: string | null }>) {
  const { since, keepSince } = useFlowAddress();
  const first = read && since === undefined;
  useEffect(() => {
    if (first) keepSince(reachedAt ?? NOTHING_SINCE);
  }, [first, reachedAt, keepSince]);
  const baseline = since === NOTHING_SINCE ? null : since;
  const at = reachedAt ?? null;
  const fresh = read && since !== undefined && at !== null && at !== baseline;
  return <WebhookCheckStep at={fresh ? at : null} copy={ZALO_CHECK} />;
}
