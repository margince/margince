// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { GrantSpec } from "../../testing/mefixture";
import {
  jsonResponse,
  type RouteMap,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { TelegramChannelPanel } from "./connectors.telegramchannel";

const meta: Meta<typeof TelegramChannelPanel> = {
  title: "Settings/Data/Integrations/Telegram",
  component: TelegramChannelPanel,
};
export default meta;
type Story = StoryObj<typeof TelegramChannelPanel>;

const ADMIN: GrantSpec = {
  channel_connection: ["read", "create", "update", "delete"],
};

const bot = {
  id: "018f3a1b-0000-7000-8000-0000000000d1",
  provider: "telegram",
  channelId: "555000111",
  channelLabel: "acme_sales_bot",
  status: "connected",
  version: 1,
  lastPolledAt: "2026-03-04T09:30:00Z",
};

function cardStory(
  channels: RouteMap[string],
  allow: GrantSpec = ADMIN,
  identity: { roles?: string[] } = {},
) {
  return () => {
    stubWithSession(
      {
        "GET /channel-connections": channels,
        "GET /channel-connections/telegram-business": () =>
          jsonResponse({ data: [] }),
        "GET /teams": () => jsonResponse({ data: [], page: {} }),
      },
      allow,
      identity,
    );
    return (
      <StoryProviders>
        <TelegramChannelPanel />
      </StoryProviders>
    );
  };
}

const list = (data: unknown[]) => () => jsonResponse({ data });

// No bot yet: the bot's Set up row, and Telegram Business locked behind it.
export const NoBotYet: Story = { render: cardStory(list([])) };

// A bot with no account linked: its row, then the Business group's Set up row.
export const BotConnected: Story = { render: cardStory(list([bot])) };

export const BotConnectedDark: Story = {
  globals: { theme: "dark" },
  render: cardStory(list([bot])),
};

// An installation that serves no messaging channels: the row stays, says why,
// and offers no verb.
export const NotAvailable: Story = {
  render: cardStory(() =>
    jsonResponse({ code: "channel_connections_not_configured" }, 503),
  ),
};

// A reader who may look but not add sees the rows without their Set up verbs.
export const NoCreateGrant: Story = {
  render: cardStory(list([]), { channel_connection: ["read", "update"] }),
};

// The seeded rep sees the bot but not the Business accounts: their group says
// who sees them instead.
export const Withheld: Story = {
  render: cardStory(
    list([bot]),
    { channel_connection: ["read"] },
    {
      roles: ["rep"],
    },
  ),
};

// The read still in flight: the card's own skeleton under its intro.
export const Loading: Story = {
  render: cardStory(() => new Promise(() => {})),
};

// The read refused: the shared failure plate with its retry, not a callout.
export const LoadFailed: Story = {
  render: cardStory(() => jsonResponse({ code: "internal" }, 500)),
};
