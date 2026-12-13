// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { type ReactNode, useId } from "react";
import type { components } from "../../api/schema";
import { Modal } from "../../design-system/atoms";
import { Checklist } from "../../design-system/checklist";
import { Heading } from "../../design-system/heading";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { hashWithParams, NO_URL_PARAMS } from "../../lib/urlstate";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { AddChannelDialog } from "./connectors.addchannel";
import { AccountFlow } from "./connectors.addchannel.account";
import { type FlowPlace, openedAt } from "./connectors.addchannel.address";
import { AccountReadiness } from "./connectors.addchannel.before";
import {
  ZALO_CHECK,
  ZaloFlow,
  ZaloValuesChecked,
} from "./connectors.addchannel.business";
import { AccountFirstMessage } from "./connectors.addchannel.firstmessage";
import type {
  Arrival,
  CustomerChannel,
  ReplyEcho,
} from "./connectors.addchannel.model";
import {
  ArrivalSteps,
  ReplyEchoStep,
  type StepNav,
  WebhookCheckStep,
} from "./connectors.addchannel.parts";
import { BotFlow } from "./connectors.addchannel.telegram";
import { WHATSAPP_CHECK } from "./connectors.addchannel.whatsapp";
import { PROVIDER_LINKS, StepLinks } from "./connectors.businesssetup";

const meta: Meta<typeof AddChannelDialog> = {
  title: "Settings/Data/Integrations/Add customer channel",
  component: AddChannelDialog,
};
export default meta;
type Story = StoryObj<typeof AddChannelDialog>;

const bot: components["schemas"]["ChannelConnection"] = {
  id: "018f3a1b-0000-7000-8000-0000000000d1",
  provider: "telegram",
  channelId: "555000111",
  channelLabel: "acme_sales_bot",
  status: "connected",
  version: 1,
};

const notConfigured = () =>
  jsonResponse(
    { status: 503, code: "channel_connections_not_configured", title: "Off" },
    503,
  );

const team = {
  id: "018f3a1b-0000-7000-8000-0000000000e1",
  name: "Sales desk",
};

const pendingLink = {
  id: "018f3a1b-0000-7000-8000-0000000000b1",
  accountId: "9001",
  ownerLabel: "Mira Keller",
  status: "pending_approval",
  captureEnabled: true,
  connectedAt: "2026-03-02T10:00:00Z",
};

type Installation = Readonly<{
  bots?: unknown[];
  businessMode?: boolean;
  webhook?: boolean;
  links?: unknown[];
  zaloOff?: boolean;
  metaApp?: boolean;
  numbers?: unknown[];
}>;

function stubInstallation(installation: Installation) {
  stubWithSession(
    {
      "GET /channel-connections": () =>
        jsonResponse({ data: installation.bots ?? [] }),
      [`GET /channel-connections/${bot.id}/setup`]: () =>
        jsonResponse({
          tokenAccepted: true,
          botUsername: bot.channelLabel,
          businessMode: installation.businessMode ?? true,
          webhookRegistered: installation.webhook ?? false,
          pendingUpdates: 0,
        }),
      "GET /channel-connections/telegram-business": () =>
        jsonResponse({ data: installation.links ?? [] }),
      "GET /channel-connections/whatsapp": () =>
        jsonResponse({ data: installation.numbers ?? [] }),
      [`GET /channel-connections/whatsapp/${NUMBER_ID}/verification`]: () =>
        jsonResponse({
          connection: installation.numbers?.[0],
          verifyToken: "demo-verify-token",
        }),
      "GET /channel-connections/zalo-oa": () =>
        installation.zaloOff
          ? notConfigured()
          : jsonResponse({
              data: [],
              webhookUrl: "https://crm.example/v1/channel-events/zalo-oa",
            }),
      "GET /channel-connections/zalo-oa/domain-verification": () =>
        jsonResponse({ locks: [] }),
      "GET /installation/oauth-apps/meta": () =>
        jsonResponse({
          provider: "meta",
          configured: Boolean(installation.metaApp),
          redirect_uris: [],
          ...(installation.metaApp ? { config_id: "demo-config" } : {}),
        }),
      "GET /teams": () => jsonResponse({ data: [team], page: {} }),
    },
    { channel_connection: ["read", "create", "update", "delete"] },
  );
}

/** The flow as the page address opens it: on `startWith`, or at a later
 *  step a reload or Meta's return lands on. */
function flowStory(
  installation: Installation,
  startWith?: CustomerChannel,
  dials: Readonly<Record<string, string>> = {},
) {
  return () => {
    stubInstallation(installation);
    const opened = new Map(openedAt(NO_URL_PARAMS, "button", startWith));
    for (const [dial, value] of Object.entries(dials)) opened.set(dial, value);
    globalThis.location.hash = hashWithParams(
      "#/settings/integrations/telegram",
      opened,
    );
    return (
      <StoryProviders>
        <AddChannelDialog />
      </StoryProviders>
    );
  };
}

const nav: StepNav = {
  back: () => undefined,
  next: () => undefined,
  connected: () => undefined,
  lost: () => undefined,
  done: () => undefined,
  last: false,
};

const place: FlowPlace = { from: "button" };
const onBot: FlowPlace = { ...place, account: bot.id };

const NUMBER_ID = "018f3a1b-0000-7000-8000-0000000000a1";

function number(webhookVerifiedAt: string | null) {
  return {
    id: NUMBER_ID,
    displayPhoneNumber: "+49 30 1234567",
    status: "connected",
    connectedAt: "2026-03-04T09:00:00Z",
    captureEnabled: true,
    webhookUrl: "https://crm.example/v1/channel-events/whatsapp",
    lastReceivedAt: null,
    webhookVerifiedAt,
  };
}

/** One later step of a flow on its own, which the dialog reaches only by
 *  walking the steps before it. It sits in a dialog, as it ships, so a locked
 *  verb keeps its reason as a line rather than a hover tip. */
function stepStory(
  installation: Installation,
  title: MessageKey,
  step: () => ReactNode,
) {
  return () => {
    stubInstallation(installation);
    return (
      <StoryProviders>
        <StepFrame title={title}>{step()}</StepFrame>
      </StoryProviders>
    );
  };
}

function StepFrame({
  title,
  children,
}: Readonly<{ title: MessageKey; children: ReactNode }>) {
  const t = useT();
  const titleId = useId();
  return (
    <Modal open onClose={() => undefined} labelledBy={titleId} intent="form">
      <Heading size="large" className="t-h2 modal-title" id={titleId}>
        {t(title)}
      </Heading>
      <div className="form-stack">{children}</div>
    </Modal>
  );
}

export const ChooseChannel: Story = { render: flowStory({}) };

export const ZaloNotAvailable: Story = {
  render: flowStory({ zaloOff: true }),
};

export const BotToken: Story = { render: flowStory({}, "bot") };

export const AccountNeedsBusinessMode: Story = {
  render: flowStory({ bots: [bot], businessMode: false }, "account"),
};

export const AccountReady: Story = {
  render: flowStory({ bots: [bot] }, "account"),
};

export const WhatsAppConnect: Story = {
  render: flowStory({ metaApp: true }, "whatsapp"),
};

export const ZaloConsole: Story = { render: flowStory({}, "zalo") };

export const Dark: Story = {
  globals: { theme: "dark" },
  render: AccountNeedsBusinessMode.render,
};

export const BotChecks: Story = {
  render: stepStory({ bots: [bot] }, "connectors.telegramTitle", () => (
    <BotFlow step={1} place={onBot} nav={nav} />
  )),
};

/** A bot the worker never polled within the grace: the step names the worker. */
const parkedBot = { ...bot, lastPolledAt: null, pollingStopped: true };

export const BotNeverPolled: Story = {
  render: stepStory({ bots: [parkedBot] }, "connectors.telegramTitle", () => (
    <BotFlow step={1} place={onBot} nav={nav} />
  )),
};

export const AccountBotNeverPolled: Story = {
  render: flowStory({ bots: [parkedBot] }, "account"),
};

export const BotWebhookSet: Story = {
  render: stepStory(
    { bots: [bot], webhook: true },
    "connectors.telegramTitle",
    () => <BotFlow step={1} place={onBot} nav={nav} />,
  ),
};

export const AccountWebhookSet: Story = {
  render: stepStory(
    { bots: [bot], webhook: true },
    "addChannel.account.name",
    () => (
      <AccountReadiness
        bot={bot}
        teams={[team]}
        nav={nav}
        onConnectBot={() => undefined}
      />
    ),
  ),
};

export const AccountOwnerLinked: Story = {
  render: stepStory(
    { bots: [bot], links: [pendingLink] },
    "addChannel.account.name",
    () => <AccountFlow step={1} place={place} nav={nav} />,
  ),
};

export const ZaloWebhook: Story = {
  render: stepStory({}, "connectors.business.zalo", () => (
    <ZaloFlow step={1} place={place} nav={nav} />
  )),
};

export const ZaloValues: Story = {
  render: stepStory({}, "connectors.business.zalo", () => (
    <ZaloFlow step={2} place={place} nav={nav} />
  )),
};

export const ZaloChecked: Story = {
  render: stepStory({}, "connectors.business.zalo", () => (
    <ZaloValuesChecked officialAccount="Demo Shop" />
  )),
};

const RECEIVED_AT = "2026-03-04T09:30:00Z";

function FirstMessageStates() {
  const t = useT();
  const send = t("addChannel.bot.send", { username: bot.channelLabel });
  const late = t("addChannel.bot.late");
  return (
    <>
      <ArrivalSteps arrival={{ state: "starting" }} send={send} late={late} />
      <ArrivalSteps arrival={{ state: "listening" }} send={send} late={late} />
      <ArrivalSteps
        arrival={{ state: "received", at: RECEIVED_AT }}
        send={send}
        late={late}
      />
      <ArrivalSteps
        arrival={{ state: "filed", at: RECEIVED_AT }}
        send={send}
        late={late}
        filedNote={t("captureActivity.outcome.captured")}
      />
      <ArrivalSteps
        arrival={{ state: "failed", at: RECEIVED_AT }}
        send={send}
        late={late}
        failure={t("captureActivity.outcome.fault")}
      />
    </>
  );
}

export const FirstMessage: Story = {
  render: stepStory({}, "connectors.telegramTitle", () => (
    <FirstMessageStates />
  )),
};

/** After the test message is filed, the reply from the WhatsApp Business
 *  app: listening, past the wait with the reason, filed, and a newer message
 *  that is still being filed or failed to file. */
function AppReplyStates() {
  const t = useT();
  const send = t("addChannel.whatsapp.send", { number: "+1 555 000 1111" });
  const ask = t("addChannel.whatsapp.echoAsk");
  const missing = t("addChannel.whatsapp.echoMissing");
  const filed: Arrival = { state: "filed", at: RECEIVED_AT };
  const echoes: readonly ReplyEcho[] = [
    { state: "listening" },
    { state: "late" },
    { state: "filed", at: "2026-03-04T09:31:00Z" },
    { state: "arrived", at: "2026-03-04T09:31:00Z", failed: false },
    { state: "arrived", at: "2026-03-04T09:31:00Z", failed: true },
  ];
  return (
    <>
      {echoes.map((echo) => (
        <ArrivalSteps
          key={echo.state === "arrived" ? `arrived-${echo.failed}` : echo.state}
          arrival={filed}
          send={send}
          late={t("addChannel.whatsapp.late")}
          after={
            <ReplyEchoStep
              echo={echo}
              ask={ask}
              missing={missing}
              failure={t("captureActivity.outcome.fault")}
              app={
                <StepLinks
                  links={[
                    {
                      href: PROVIDER_LINKS.whatsappWeb,
                      label: "addChannel.whatsapp.echoAppLink",
                    },
                  ]}
                />
              }
            />
          }
        />
      ))}
    </>
  );
}

export const ReplyFromTheApp: Story = {
  render: stepStory({}, "connectors.business.whatsapp", () => (
    <AppReplyStates />
  )),
};

export const ReplyFromTheAppDark: Story = {
  globals: { theme: "dark" },
  render: ReplyFromTheApp.render,
};

/** A number entered by hand, reopened after its connect: the steps resume at
 *  the webhook, and wait for Meta's check of the Callback URL. */
export const WhatsAppWebhookWaiting: Story = {
  render: flowStory({ numbers: [number(null)] }, "whatsapp", {
    add_step: "webhook",
    add_account: NUMBER_ID,
  }),
};

/** Meta's check reached Margince with this number's verify token. */
export const WhatsAppWebhookVerified: Story = {
  render: flowStory({ numbers: [number(RECEIVED_AT)] }, "whatsapp", {
    add_step: "webhook",
    add_account: NUMBER_ID,
  }),
};

/** A number Meta connected skips the webhook: the trail ticks it, and the
 *  test message follows the connect. */
export const WhatsAppSignupTestMessage: Story = {
  render: flowStory({ numbers: [number(RECEIVED_AT)] }, "whatsapp", {
    add_step: "message",
    add_account: NUMBER_ID,
    add_via: "meta",
  }),
};

export const WhatsAppSignupTestMessageDark: Story = {
  ...WhatsAppSignupTestMessage,
  globals: { theme: "dark" },
};

function NumberTestMessage() {
  const t = useT();
  return (
    <AccountFirstMessage
      provider="whatsapp"
      id={NUMBER_ID}
      nav={nav}
      send={(name) => t("addChannel.whatsapp.send", { number: name })}
    />
  );
}

/** The test message step on its own, waiting for a message newer than the
 *  number's last one. */
export const TestMessageWaiting: Story = {
  render: stepStory(
    { numbers: [number(RECEIVED_AT)] },
    "addChannel.step.firstMessage",
    () => <NumberTestMessage />,
  ),
};

function SetupCheckLines() {
  return (
    <>
      <Checklist>
        <WebhookCheckStep at={null} copy={WHATSAPP_CHECK} />
        <WebhookCheckStep at={RECEIVED_AT} copy={WHATSAPP_CHECK} />
      </Checklist>
      <Checklist>
        <WebhookCheckStep at={null} copy={ZALO_CHECK} />
        <WebhookCheckStep at={RECEIVED_AT} copy={ZALO_CHECK} />
      </Checklist>
    </>
  );
}

/** Meta's callback check and Zalo's webhook check, waiting and ticked. */
export const SetupChecks: Story = {
  render: stepStory({}, "addChannel.step.webhook", () => <SetupCheckLines />),
};

export const SetupChecksDark: Story = {
  ...SetupChecks,
  globals: { theme: "dark" },
};
