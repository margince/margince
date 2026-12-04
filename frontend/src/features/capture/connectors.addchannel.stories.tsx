// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { AddChannelDialog } from "./connectors.addchannel";
import type { CustomerChannel } from "./connectors.addchannel.model";

const meta: Meta<typeof AddChannelDialog> = {
  title: "Settings/Data/Integrations/Add customer channel",
  component: AddChannelDialog,
};
export default meta;
type Story = StoryObj<typeof AddChannelDialog>;

const bot = {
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

type Installation = Readonly<{
  bots?: unknown[];
  businessMode?: boolean;
  zaloOff?: boolean;
  metaApp?: boolean;
}>;

function flowStory(installation: Installation, startWith?: CustomerChannel) {
  return () => {
    stubWithSession(
      {
        "GET /channel-connections": () =>
          jsonResponse({ data: installation.bots ?? [] }),
        [`GET /channel-connections/${bot.id}/setup`]: () =>
          jsonResponse({
            tokenAccepted: true,
            botUsername: bot.channelLabel,
            businessMode: installation.businessMode ?? true,
            webhookRegistered: false,
            pendingUpdates: 0,
          }),
        "GET /channel-connections/telegram-business": () =>
          jsonResponse({ data: [] }),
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
        "GET /teams": () =>
          jsonResponse({
            data: [
              {
                id: "018f3a1b-0000-7000-8000-0000000000e1",
                name: "Sales desk",
              },
            ],
            page: {},
          }),
      },
      { channel_connection: ["read", "create", "update", "delete"] },
    );
    return (
      <StoryProviders>
        <AddChannelDialog startWith={startWith} onClose={() => undefined} />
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
