// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { useT } from "../../i18n";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { AddChannelDialog } from "./connectors.addchannel";
import { AccountFlow } from "./connectors.addchannel.account";
import { AccountReadiness } from "./connectors.addchannel.before";
import { ZaloFlow, ZaloValuesChecked } from "./connectors.addchannel.business";
import type { CustomerChannel } from "./connectors.addchannel.model";
import { ArrivalSteps, type StepNav } from "./connectors.addchannel.parts";
import { BotFlow } from "./connectors.addchannel.telegram";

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
      "GET /channel-connections/whatsapp": () => jsonResponse({ data: [] }),
      "GET /channel-connections/zalo-oa": () =>
        installation.zaloOff ? notConfigured() : jsonResponse({ data: [] }),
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

function flowStory(installation: Installation, startWith?: CustomerChannel) {
  return () => {
    stubInstallation(installation);
    return (
      <StoryProviders>
        <AddChannelDialog startWith={startWith} onClose={() => undefined} />
      </StoryProviders>
    );
  };
}

const nav: StepNav = {
  back: () => undefined,
  next: () => undefined,
  done: () => undefined,
  last: false,
};

/** One later step of a flow on its own, which the dialog reaches only by
 *  walking the steps before it. */
function stepStory(installation: Installation, step: () => ReactNode) {
  return () => {
    stubInstallation(installation);
    return (
      <StoryProviders>
        <div className="form-stack">{step()}</div>
      </StoryProviders>
    );
  };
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
  render: stepStory({ bots: [bot] }, () => <BotFlow step={1} nav={nav} />),
};

export const BotWebhookSet: Story = {
  render: stepStory({ bots: [bot], webhook: true }, () => (
    <BotFlow step={1} nav={nav} />
  )),
};

export const AccountWebhookSet: Story = {
  render: stepStory({ bots: [bot], webhook: true }, () => (
    <AccountReadiness
      bot={bot}
      teams={[team]}
      nav={nav}
      onConnectBot={() => undefined}
    />
  )),
};

export const AccountOwnerLinked: Story = {
  render: stepStory({ bots: [bot], links: [pendingLink] }, () => (
    <AccountFlow step={1} nav={nav} />
  )),
};

export const ZaloValues: Story = {
  render: stepStory({}, () => <ZaloFlow step={1} nav={nav} />),
};

export const ZaloChecked: Story = {
  render: stepStory({}, () => (
    <ZaloValuesChecked officialAccount="Demo Shop" />
  )),
};

const RECEIVED_AT = "2026-03-04T09:30:00Z";

function FirstMessageStates() {
  const t = useT();
  const send = t("addChannel.bot.send", { username: bot.channelLabel });
  return (
    <>
      <ArrivalSteps arrival={{ state: "starting" }} send={send} />
      <ArrivalSteps arrival={{ state: "listening" }} send={send} />
      <ArrivalSteps
        arrival={{ state: "received", at: RECEIVED_AT }}
        send={send}
      />
      <ArrivalSteps
        arrival={{ state: "filed", at: RECEIVED_AT }}
        send={send}
        filedNote={t("captureActivity.outcome.captured")}
      />
      <ArrivalSteps
        arrival={{ state: "failed", at: RECEIVED_AT }}
        send={send}
        failure={t("captureActivity.outcome.fault")}
      />
    </>
  );
}

export const FirstMessage: Story = {
  render: stepStory({}, () => <FirstMessageStates />),
};
