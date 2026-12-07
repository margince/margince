// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  jsonResponse,
  type RouteMap,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import type { BotProvider } from "./botcopy";
import { WorkspaceBotPanel } from "./connectors.telegram";

// The workspace's Telegram bot on Integrations. Every story but the read-only
// one draws an administrator's view, so the verbs its layout is judged with show.
function stubAsBotManager(routes: RouteMap) {
  stubWithSession(routes, {
    channel_connection: ["read", "create", "update", "delete"],
  });
}

const meta: Meta<typeof WorkspaceBotPanel> = {
  title: "Settings/Data/Integrations/Telegram bot",
  component: WorkspaceBotPanel,
};
export default meta;
type Story = StoryObj<typeof WorkspaceBotPanel>;

// Three states. No bot yet shows the connect verb. Live bots get a row each. A
// deployment with no credential store to seal a token in answers 503, a
// feature-off state and not an error.
function telegramStory(
  channels: unknown[] | null,
  stub: (routes: RouteMap) => void = stubAsBotManager,
  provider: BotProvider = "telegram",
) {
  return routeStory(
    () =>
      channels === null
        ? jsonResponse({ code: "channel_credentials_not_configured" }, 503)
        : jsonResponse({ data: channels }),
    stub,
    provider,
  );
}

function routeStory(
  answer: RouteMap[string],
  stub: (routes: RouteMap) => void = stubAsBotManager,
  provider: BotProvider = "telegram",
) {
  return () => {
    stub({ "GET /channel-connections": answer });
    return (
      <StoryProviders>
        <WorkspaceBotPanel provider={provider} />
      </StoryProviders>
    );
  };
}

const salesBot = {
  id: "018f3a1b-0000-7000-8000-0000000000d1",
  provider: "telegram",
  channelId: "555000111",
  channelLabel: "acme_sales_bot",
  status: "connected",
  version: 1,
};

export const TelegramNoBotYet: Story = { render: telegramStory([]) };

// Two live bots is the state a send refuses outright in. This panel is the only
// surface that can end it, so both have to be here, each with its own
// Disconnect.
export const TelegramTwoBots: Story = {
  render: telegramStory([
    salesBot,
    {
      ...salesBot,
      id: "018f3a1b-0000-7000-8000-0000000000d2",
      channelId: "555000222",
      channelLabel: "acme_support_bot",
      status: "pending",
    },
  ]),
};

export const TelegramNotConfigured: Story = { render: telegramStory(null) };

// The seeded rep reads the bot and may change none of it: the roster without
// a verb, and one line naming who can act instead.
export const TelegramReadOnly: Story = {
  render: telegramStory([salesBot], (routes) =>
    stubWithSession(
      routes,
      { channel_connection: ["read"] },
      { roles: ["rep"] },
    ),
  ),
};

// `--textMuted` (the description) against `--textMeta` (the bot handle) is
// the pair most likely to collapse into one grey under the dark accent lift.
export const TelegramDark: Story = {
  globals: { theme: "dark" },
  render: telegramStory([salesBot]),
};

// A stopped bot says why on its row: another reader holds its updates, or
// Telegram refused its token. Each names its own remedy. Telegram's answers to
// Check setup stay clean beside another reader, so the row's reason leads there.
export const TelegramStoppedByAnotherReader: Story = {
  render: telegramStory([{ ...salesBot, status: "error" }], (routes) =>
    stubAsBotManager({
      ...routes,
      [`GET /channel-connections/${salesBot.id}/setup`]: () =>
        jsonResponse({
          tokenAccepted: true,
          botUsername: salesBot.channelLabel,
          businessMode: true,
          webhookRegistered: false,
          pendingUpdates: 0,
        }),
    }),
  ),
};

export const TelegramTokenRefused: Story = {
  render: telegramStory([{ ...salesBot, status: "reauth_required" }]),
};

// The read still in flight: the panel's own skeleton under its intro.
export const TelegramLoading: Story = {
  render: routeStory(() => new Promise(() => {})),
};

// The read refused: the shared failure plate with its retry, not a callout.
export const TelegramLoadFailed: Story = {
  render: routeStory(() => jsonResponse({ code: "internal" }, 500)),
};

const chatBot = {
  ...salesBot,
  id: "018f3a1b-0000-7000-8000-0000000000d3",
  provider: "dispact",
  channelId: "team-acme",
  channelLabel: "margince",
  address: "https://chat.example.com",
};

// The Dispact panel beside it reads the same list and draws only its own bot.
export const DispactNoBotYet: Story = {
  render: telegramStory([salesBot], stubAsBotManager, "dispact"),
};

export const DispactConnected: Story = {
  render: telegramStory([salesBot, chatBot], stubAsBotManager, "dispact"),
};
