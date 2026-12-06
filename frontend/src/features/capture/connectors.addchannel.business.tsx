// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery, useQueryClient } from "@tanstack/react-query";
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
import { accountArrival, settledAnswer } from "./connectors.addchannel.model";
import {
  ArrivalSteps,
  StepActions,
  type StepNav,
  useBaseline,
} from "./connectors.addchannel.parts";
import { WhatsAppConnectChoice } from "./connectors.addchannel.whatsapp";
import {
  type BusinessProvider,
  businessAccountsKey,
  type CreatedBusinessAccount,
  checkWhatsAppSetup,
  listBusinessAccounts,
} from "./connectors.businessapi";
import { ConnectBusinessDialog } from "./connectors.businessdialogs";
import { businessAccountProgress } from "./connectors.businesshealth";
import {
  httpsWebhook,
  PROVIDER_LINKS,
  SetupValue,
  StepLinks,
  WhatsAppWebhookSteps,
  ZaloWebhookSteps,
} from "./connectors.businesssetup";
import { WhatsAppSetupFacts } from "./connectors.whatsappsetup";

const LISTEN_MS = 5000;

/** The existing connect dialog of a provider, opened from a step, whose new
 *  account the flow keeps for the steps after it. */
function useConnectDialog(provider: BusinessProvider) {
  const qc = useQueryClient();
  const roster = useRoster("team", true);
  const teams = (roster.data ?? []).filter(isTeam);
  const [open, setOpen] = useState(false);
  const [created, setCreated] = useState<CreatedBusinessAccount | null>(null);
  const dialog = open && (
    <ConnectBusinessDialog
      provider={provider}
      teams={teams}
      onClose={() => setOpen(false)}
      onCreated={(account) => {
        setOpen(false);
        setCreated(account);
        void qc.invalidateQueries({ queryKey: businessAccountsKey(provider) });
      }}
    />
  );
  return { roster, created, open: () => setOpen(true), dialog };
}

/** Connect with Meta or by hand, the webhook, then a test message. */
export function WhatsAppFlow({
  step,
  nav,
}: Readonly<{ step: number; nav: StepNav }>) {
  const t = useT();
  const connect = useConnectDialog("whatsapp");
  const { created } = connect;
  let body = null;
  if (step === 0 && created) {
    body = <WhatsAppConfirmed created={created} nav={nav} />;
  } else if (step === 0) {
    body = (
      <>
        <WhatsAppConnectChoice onManual={connect.open} />
        <RosterFailedLine kind="team" roster={connect.roster} />
        <StepActions
          nav={nav}
          waitFor={t("addChannel.whatsapp.connectFirst")}
        />
      </>
    );
  } else if (created && step === 1) {
    body = (
      <>
        <WhatsAppWebhookSteps
          webhookUrl={created.webhookUrl}
          verifyToken={created.verifyToken}
        />
        <StepActions nav={nav} />
      </>
    );
  } else if (created) {
    body = (
      <AccountFirstMessage
        provider="whatsapp"
        id={created.id}
        nav={nav}
        send={(name) => t("addChannel.whatsapp.send", { number: name })}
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

/** What Meta confirmed on connect, and the existing setup check to ask again.
 *  The way on holds while a check runs or after one failed. */
function WhatsAppConfirmed({
  created,
  nav,
}: Readonly<{ created: CreatedBusinessAccount; nav: StepNav }>) {
  const t = useT();
  const check = useQuery({
    queryKey: ["whatsapp-setup", created.id],
    queryFn: () => checkWhatsAppSetup(created.id),
    initialData: created.setup,
    staleTime: Number.POSITIVE_INFINITY,
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
  });
  const facts = check.data && !check.isError ? check.data : undefined;
  return (
    <>
      {facts && <WhatsAppSetupFacts setup={facts} />}
      <ErrorLine error={!check.isFetching && check.isError && check.error} />
      <div>
        <Button
          pending={check.isFetching}
          onClick={() => {
            void check.refetch();
          }}
        >
          {t("connectors.whatsapp.checkAgain")}
        </Button>
      </div>
      <StepActions
        nav={nav}
        waitFor={settledAnswer(check) ? undefined : t("addChannel.fixFirst")}
      />
    </>
  );
}

/** Zalo's own order: the app and its domain, the webhook, which makes Zalo
 *  show the OA secret key, then the tokens and the values, then a test. */
export function ZaloFlow({
  step,
  nav,
}: Readonly<{ step: number; nav: StepNav }>) {
  const t = useT();
  const connect = useConnectDialog("zalo-oa");
  const { created } = connect;
  const list = useQuery({
    queryKey: businessAccountsKey("zalo-oa"),
    queryFn: () => listBusinessAccounts("zalo-oa"),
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
            <ChecklistStep
              state="open"
              title={t("addChannel.zalo.secretKey")}
              caption={t("addChannel.zalo.secretKeyHelp")}
            />
          }
        />
        <ErrorLine error={list.isError && list.error} />
        <StepActions nav={nav} />
      </>
    );
  } else if (step === 2) {
    body = (
      <>
        {created ? (
          <ZaloValuesChecked officialAccount={created.officialAccount} />
        ) : (
          <ZaloConnectSteps onEnter={connect.open} />
        )}
        <RosterFailedLine kind="team" roster={connect.roster} />
        <StepActions
          nav={nav}
          waitFor={created ? undefined : t("addChannel.zalo.connectFirst")}
        />
      </>
    );
  } else if (created) {
    body = (
      <AccountFirstMessage
        provider="zalo-oa"
        id={created.id}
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
        <StepLinks
          links={[
            {
              href: PROVIDER_LINKS.zaloConsole,
              label: "addChannel.zalo.consoleLink",
            },
            {
              href: PROVIDER_LINKS.zaloSetupGuide,
              label: "addChannel.zalo.guideLink",
            },
          ]}
        />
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
function AccountFirstMessage({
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
  const query = useQuery({
    queryKey: businessAccountsKey(provider),
    queryFn: () => listBusinessAccounts(provider),
    refetchInterval: LISTEN_MS,
  });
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
