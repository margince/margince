// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Panel, PanelBody } from "../../design-system/panel";
import { ProviderList } from "../../design-system/providerrow";
import type { MessageKey } from "../../i18n/en";
import {
  jsonResponse,
  type RouteMap,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import type { BotProvider } from "./botcopy";
import { WorkspaceBotRows } from "./connectors.telegram";

// The workspace's bots as rows of a channel card. Every story but the read-only
// one draws an administrator's view, so the verbs its layout is judged with show.
function stubAsBotManager(routes: RouteMap) {
  stubWithSession(routes, {
    channel_connection: ["read", "create", "update", "delete"],
  });
}

const meta: Meta<typeof WorkspaceBotRows> = {
  title: "Settings/Data/Integrations/Workspace bot rows",
  component: WorkspaceBotRows,
};
export default meta;
type Story = StoryObj<typeof WorkspaceBotRows>;

const SET_UP_FACTS: Readonly<Record<BotProvider, MessageKey>> = {
  telegram: "connectors.channel.botFact",
  dispact: "connectors.bot.dispactEmptyNote",
};

type RowsStory = Readonly<{
  /** The list GET /channel-connections answers; null answers the 503 of an
   *  installation that serves no messaging channels. */
  channels: unknown[] | null;
  provider?: BotProvider;
  /** Whether the card offers a Set up row while the provider has no bot. */
  offerSetUp?: boolean;
  stub?: (routes: RouteMap) => void;
  routes?: RouteMap;
}>;

function rowsStory({
  channels,
  provider = "telegram",
  offerSetUp = true,
  stub = stubAsBotManager,
  routes = {},
}: RowsStory) {
  return () => {
    stub({
      "GET /channel-connections": () =>
        channels === null
          ? jsonResponse({ code: "channel_connections_not_configured" }, 503)
          : jsonResponse({ data: channels }),
      ...routes,
    });
    return (
      <StoryProviders>
        <Panel title="Bots">
          <PanelBody>
            <ProviderList headingLevel="h4">
              <WorkspaceBotRows
                provider={provider}
                setUpFacts={offerSetUp ? SET_UP_FACTS[provider] : undefined}
              />
            </ProviderList>
          </PanelBody>
        </Panel>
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

export const TelegramNoBotYet: Story = { render: rowsStory({ channels: [] }) };

// Two live bots is the state a send refuses outright in. These rows are the
// only surface that can end it, so both are here, each with its own menu.
export const TelegramTwoBots: Story = {
  render: rowsStory({
    channels: [
      salesBot,
      {
        ...salesBot,
        id: "018f3a1b-0000-7000-8000-0000000000d2",
        channelId: "555000222",
        channelLabel: "acme_support_bot",
        status: "connected",
      },
    ],
  }),
};

export const TelegramNotAvailable: Story = {
  render: rowsStory({ channels: null }),
};

// `--textMuted` (the facts) against `--textMeta` (the bot handle) is the pair
// most likely to collapse into one grey under the dark accent lift.
export const TelegramDark: Story = {
  globals: { theme: "dark" },
  render: rowsStory({
    channels: [
      {
        ...salesBot,
        lastPolledAt: "2026-03-04T09:30:00Z",
        lastUpdateAt: "2026-03-04T09:00:00Z",
      },
    ],
  }),
};

// A stopped bot says why on its row: another reader holds its updates, or
// Telegram refused its token. Telegram's answers to Check setup stay clean
// beside another reader, so the row's reason leads there.
export const TelegramStoppedByAnotherReader: Story = {
  render: rowsStory({
    channels: [{ ...salesBot, status: "error" }],
    routes: {
      [`GET /channel-connections/${salesBot.id}/setup`]: () =>
        jsonResponse({
          tokenAccepted: true,
          botUsername: salesBot.channelLabel,
          businessMode: true,
          webhookRegistered: false,
          pendingUpdates: 0,
        }),
    },
  }),
};

// The one state whose fix leads the row: Replace token as its visible action.
export const TelegramTokenRefused: Story = {
  render: rowsStory({ channels: [{ ...salesBot, status: "reauth_required" }] }),
};

// Connected, yet the poller has not read it since: the warning badge and when.
export const TelegramNotPolling: Story = {
  render: rowsStory({
    channels: [
      {
        ...salesBot,
        lastPolledAt: "2026-03-04T09:30:00Z",
        pollingStopped: true,
      },
    ],
  }),
};

// Read on time, yet its messages fail to file: Needs attention with the cause.
export const TelegramMessagesNotFiled: Story = {
  render: rowsStory({ channels: [{ ...salesBot, failedEvents: true }] }),
};

const chatBot = {
  ...salesBot,
  id: "018f3a1b-0000-7000-8000-0000000000d3",
  provider: "dispact",
  channelId: "team-acme",
  channelLabel: "margince",
  address: "https://chat.example.com",
};

// The Dispact rows read the same list and draw only their own bot.
export const DispactNoBotYet: Story = {
  render: rowsStory({ channels: [salesBot], provider: "dispact" }),
};

export const DispactConnected: Story = {
  render: rowsStory({ channels: [salesBot, chatBot], provider: "dispact" }),
};

export const DispactTokenRefused: Story = {
  render: rowsStory({
    channels: [{ ...chatBot, status: "reauth_required" }],
    provider: "dispact",
  }),
};

// A Dispact bot left over after the company chose another service: no Set up
// row, but the bot keeps its Disconnect.
export const DispactLeftOver: Story = {
  render: rowsStory({
    channels: [chatBot],
    provider: "dispact",
    offerSetUp: false,
  }),
};

// The seeded rep reads the bot and may change none of it: the row, no menu.
export const DispactReadOnly: Story = {
  render: rowsStory({
    channels: [chatBot],
    provider: "dispact",
    stub: (routes) =>
      stubWithSession(
        routes,
        { channel_connection: ["read"] },
        { roles: ["rep"] },
      ),
  }),
};
