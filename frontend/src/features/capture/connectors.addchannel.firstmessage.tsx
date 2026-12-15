// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { ErrorLine } from "../../design-system/errorline";
import { formatDateTime } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useViewerZone } from "../../lib/viewerzone";
import {
  accountArrival,
  type EchoStart,
  replyEcho,
} from "./connectors.addchannel.model";
import {
  ArrivalSteps,
  ReplyEchoStep,
  StepActions,
  type StepNav,
  useBaseline,
} from "./connectors.addchannel.parts";
import {
  type BusinessAccount,
  type BusinessProvider,
  useBusinessAccounts,
} from "./connectors.businessapi";
import { businessAccountProgress } from "./connectors.businesshealth";
import {
  PROVIDER_LINKS,
  type ProviderLink,
  StepLinks,
} from "./connectors.businesssetup";

export const LISTEN_MS = 5000;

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
        late={t(LATE_COPY[provider])}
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

/** What stops a test message reaching the account, worded per provider. */
const LATE_COPY: Readonly<Record<BusinessProvider, MessageKey>> = {
  whatsapp: "addChannel.whatsapp.late",
  "zalo-oa": "addChannel.zalo.late",
};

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
