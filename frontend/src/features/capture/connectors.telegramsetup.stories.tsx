// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { MessageKey } from "../../i18n/en";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { TelegramSetupDialog } from "./connectors.telegramsetup";

const meta: Meta<typeof TelegramSetupDialog> = {
  title: "Settings/Data/Integrations/Telegram setup check",
  component: TelegramSetupDialog,
};
export default meta;
type Story = StoryObj<typeof TelegramSetupDialog>;

const ID = "018f3a1b-0000-7000-8000-0000000000d1";

function setupStory(
  answer: () => Response | Promise<Response>,
  stopReason?: MessageKey,
) {
  return () => {
    stubWithSession(
      { [`GET /channel-connections/${ID}/setup`]: answer },
      { channel_connection: ["read", "update"] },
    );
    return (
      <StoryProviders>
        <TelegramSetupDialog
          connectionId={ID}
          username="acme_sales_bot"
          stopReason={stopReason}
          onClose={() => undefined}
        />
      </StoryProviders>
    );
  };
}

export const AllGood: Story = {
  render: setupStory(() =>
    jsonResponse({
      tokenAccepted: true,
      botUsername: "acme_sales_bot",
      businessMode: true,
      webhookRegistered: false,
      pendingUpdates: 0,
    }),
  ),
};

// Every answer that needs a move: a webhook in the poller's way, a backlog and
// Business Mode off.
export const NeedsWork: Story = {
  render: setupStory(() =>
    jsonResponse({
      tokenAccepted: true,
      botUsername: "acme_sales_bot",
      businessMode: false,
      webhookRegistered: true,
      pendingUpdates: 37,
    }),
  ),
};

// The row says Sync error: another program polls the bot, and Telegram's
// answers stay clean, so the row's reason leads.
export const AnotherProgramReads: Story = {
  render: setupStory(
    () =>
      jsonResponse({
        tokenAccepted: true,
        botUsername: "acme_sales_bot",
        businessMode: true,
        webhookRegistered: false,
        pendingUpdates: 0,
      }),
    "connectors.telegramRivalReason",
  ),
};

export const TokenRefused: Story = {
  render: setupStory(() => jsonResponse({ tokenAccepted: false })),
};

export const TelegramUnreachable: Story = {
  render: setupStory(() =>
    jsonResponse(
      {
        code: "channel_provider_unreachable",
        detail:
          "The messaging provider could not be reached. Nothing was changed — retry once the provider is back.",
      },
      502,
    ),
  ),
};

export const Dark: Story = {
  globals: { theme: "dark" },
  render: NeedsWork.render,
};
