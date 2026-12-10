// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { TelegramChannelPanel } from "./connectors.telegramchannel";

// The Business accounts as the Telegram card draws them, under its bot.
const meta: Meta<typeof TelegramChannelPanel> = {
  title: "Settings/Data/Integrations/Telegram business",
  component: TelegramChannelPanel,
};
export default meta;
type Story = StoryObj<typeof TelegramChannelPanel>;

const bot = {
  id: "018f3a1b-0000-7000-8000-0000000000d1",
  provider: "telegram",
  channelId: "555000111",
  channelLabel: "acme_sales_bot",
  status: "connected",
  version: 1,
  // A polling bot, so only the stories that stop it show its accounts stopped.
  lastPolledAt: "2026-03-04T09:30:00Z",
  pollingStopped: false,
};

function accountsStory(accounts: unknown[], botStatus = "connected") {
  return () => {
    stubWithSession(
      {
        "GET /channel-connections": () =>
          jsonResponse({ data: [{ ...bot, status: botStatus }] }),
        "GET /teams": () =>
          jsonResponse({
            data: [{ id: TEAM_ID, name: "Sales desk" }],
            page: {},
          }),
        "GET /channel-connections/telegram-business": () =>
          jsonResponse({ data: accounts }),
      },
      { channel_connection: ["read", "create", "update", "delete"] },
    );
    return (
      <StoryProviders>
        <TelegramChannelPanel />
      </StoryProviders>
    );
  };
}

const TEAM_ID = "018f3a1b-0000-7000-8000-0000000000e1";

const base = {
  accountId: "9001",
  connectedAt: "2026-03-02T10:00:00Z",
};

// No account linked yet: the group's Set up row, which opens the guided steps.
export const NoAccountLinked: Story = { render: accountsStory([]) };

// One account per status: waiting, live and switched off by its owner.
export const EveryStatus: Story = {
  render: accountsStory([
    {
      ...base,
      id: "018f3a1b-0000-7000-8000-0000000000b1",
      ownerLabel: "Mira Keller",
      status: "pending_approval",
      captureEnabled: true,
    },
    {
      ...base,
      id: "018f3a1b-0000-7000-8000-0000000000b2",
      ownerLabel: "Jonas Weiss",
      status: "connected",
      captureEnabled: true,
      approvedAt: "2026-03-03T10:00:00Z",
      seatId: "018f3a1b-0000-7000-8000-0000000000f1",
      readerTeamId: TEAM_ID,
      mailVisibility: "held",
    },
    {
      ...base,
      id: "018f3a1b-0000-7000-8000-0000000000b3",
      ownerLabel: "Lena Brandt",
      status: "disconnected",
      captureEnabled: true,
    },
  ]),
};

// Approved accounts: one held for its team, one shared, and a member's own.
export const ReaderTeamAndVisibility: Story = {
  render: accountsStory([
    {
      ...base,
      id: "018f3a1b-0000-7000-8000-0000000000b2",
      ownerLabel: "Jonas Weiss",
      status: "connected",
      captureEnabled: true,
      approvedAt: "2026-03-03T10:00:00Z",
      seatId: "018f3a1b-0000-7000-8000-0000000000f1",
      readerTeamId: TEAM_ID,
      mailVisibility: "held",
    },
    {
      ...base,
      id: "018f3a1b-0000-7000-8000-0000000000b4",
      ownerLabel: "Ada Lovell",
      status: "connected",
      captureEnabled: true,
      approvedAt: "2026-03-03T10:00:00Z",
      seatId: "018f3a1b-0000-7000-8000-0000000000f2",
      readerTeamId: TEAM_ID,
      mailVisibility: "shared",
    },
    {
      ...base,
      id: "018f3a1b-0000-7000-8000-0000000000b5",
      ownerLabel: "Sam Reed",
      status: "connected",
      captureEnabled: true,
      approvedAt: "2026-03-03T10:00:00Z",
      seatId: "018f3a1b-0000-7000-8000-0000000000f3",
      readerTeamId: null,
      mailVisibility: "classified",
    },
  ]),
};

// The bot another reader holds: an approved account under it is paused, and
// its row points at the bot rather than at the account.
export const PausedUnderAStoppedBot: Story = {
  render: accountsStory(
    [
      {
        ...base,
        id: "018f3a1b-0000-7000-8000-0000000000b2",
        ownerLabel: "Jonas Weiss",
        status: "connected",
        captureEnabled: true,
        approvedAt: "2026-03-03T10:00:00Z",
        seatId: "018f3a1b-0000-7000-8000-0000000000f1",
        readerTeamId: TEAM_ID,
        mailVisibility: "held",
      },
    ],
    "error",
  ),
};

// Telegram refused the bot's token. The account's row says so and sends the
// reader to Replace token on the bot row; its menu also checks the bot.
export const UnderABotWhoseTokenWasRefused: Story = {
  render: accountsStory(
    [
      {
        ...base,
        id: "018f3a1b-0000-7000-8000-0000000000b2",
        ownerLabel: "Jonas Weiss",
        status: "connected",
        captureEnabled: true,
        approvedAt: "2026-03-03T10:00:00Z",
        seatId: "018f3a1b-0000-7000-8000-0000000000f1",
        readerTeamId: TEAM_ID,
        mailVisibility: "held",
        lastReceivedAt: "2026-03-04T09:00:00Z",
        lastProcessedAt: "2026-03-04T09:00:05Z",
      },
    ],
    "reauth_required",
  ),
};

// A link Telegram sent again for an account approved before: the seat's team
// is known, and the row says why approval is needed once more.
export const ApprovalNeededAgain: Story = {
  render: accountsStory([
    {
      ...base,
      id: "018f3a1b-0000-7000-8000-0000000000b4",
      ownerLabel: "Jonas Weiss",
      status: "pending_approval",
      captureEnabled: true,
      readerTeamId: TEAM_ID,
    },
  ]),
};

// The same wait, dated, after customers wrote: the row counts what it cost.
export const ApprovalNeededAgainWithMessagesNotKept: Story = {
  render: accountsStory([
    {
      ...base,
      id: "018f3a1b-0000-7000-8000-0000000000b4",
      ownerLabel: "Jonas Weiss",
      status: "pending_approval",
      captureEnabled: true,
      readerTeamId: TEAM_ID,
      linkChangedAt: "2026-03-04T09:30:00Z",
      heldForApproval: 3,
    },
  ]),
};

// Capture paused on an approved account: Resume capture leads the row, and the
// menu keeps only who reads it and Disconnect.
export const CaptureOff: Story = {
  render: accountsStory([
    {
      ...base,
      id: "018f3a1b-0000-7000-8000-0000000000b2",
      ownerLabel: "Jonas Weiss",
      status: "connected",
      captureEnabled: false,
      approvedAt: "2026-03-03T10:00:00Z",
      seatId: "018f3a1b-0000-7000-8000-0000000000f1",
      readerTeamId: TEAM_ID,
      mailVisibility: "held",
    },
  ]),
};
