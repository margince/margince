/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import {
  botManager,
  type ChannelConnection,
  menuItem,
  openActions,
  render,
  stubApi,
} from "./connectors.telegram.testkit";
import { TelegramChannelPanel } from "./connectors.telegramchannel";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("a Telegram bot that stopped polling", () => {
  // The server judges a stopped bot, so the row reads no clock of its own.
  const polledAt = Date.parse("2026-03-02T09:00:00Z");
  const minutesAgo = (minutes: number) =>
    new Date(polledAt - minutes * 60_000).toISOString();
  const bot: ChannelConnection = {
    id: "018f3a1b-0000-7000-8000-0000000000e9",
    provider: "telegram",
    channelId: "555000444",
    channelLabel: "quiet_bot",
    status: "connected",
    version: 1,
    createdAt: minutesAgo(600),
  };

  it("shows when it last polled and saw an update, with no warning", async () => {
    stubApi({
      channels: [
        { ...bot, lastPolledAt: minutesAgo(1), lastUpdateAt: minutesAgo(30) },
      ],
      me: botManager,
    });
    render(<TelegramChannelPanel />);

    const row = await screen.findByTestId("telegram-connection");
    expect(within(row).getByText(/Last checked for messages/)).toBeVisible();
    expect(within(row).getByText(/Last update/)).toBeVisible();
    expect(
      within(row).queryByText(englishCopy["connectors.business.attention"]),
    ).toBeNull();
  });

  it("warns that it has not polled since the last poll", async () => {
    stubApi({
      channels: [
        { ...bot, lastPolledAt: minutesAgo(45), pollingStopped: true },
      ],
      me: botManager,
    });
    render(<TelegramChannelPanel />);

    const row = await screen.findByTestId("telegram-connection");
    expect(
      within(row).getByText(englishCopy["connectors.business.attention"]),
    ).toBeVisible();
    expect(
      within(row).getByText(/has not read this bot’s messages since/),
    ).toBeVisible();
  });

  it("says a bot that never polled has not polled yet", async () => {
    stubApi({ channels: [{ ...bot, pollingStopped: true }], me: botManager });
    render(<TelegramChannelPanel />);

    const row = await screen.findByTestId("telegram-connection");
    expect(
      within(row).getByText(englishCopy["connectors.telegramNeverPolled"]),
    ).toBeVisible();
  });

  it("leads the setup check with the same silence the row reports", async () => {
    const user = userEvent.setup();
    stubApi({
      channels: [
        { ...bot, lastPolledAt: minutesAgo(45), pollingStopped: true },
      ],
      me: botManager,
      setup: {
        tokenAccepted: true,
        webhookRegistered: false,
        pendingUpdates: 0,
      },
    });
    render(<TelegramChannelPanel />);

    await openActions(user, "quiet_bot");
    await user.click(
      await menuItem(englishCopy["connectors.telegramSetup.check"]),
    );
    const dialog = await screen.findByRole("dialog");
    expect(
      await within(dialog).findByText(/has not read this bot’s messages since/),
    ).toBeVisible();
  });

  it("offers no retry for a bot the endpoint would refuse", async () => {
    const user = userEvent.setup();
    stubApi({
      channels: [{ ...bot, status: "error", lastPolledAt: minutesAgo(1) }],
      me: botManager,
    });
    render(<TelegramChannelPanel />);

    await openActions(user, "quiet_bot");
    await menuItem("Disconnect");
    expect(
      screen.queryByRole("button", {
        name: englishCopy["connectors.business.retryEvents"],
      }),
    ).toBeNull();
  });

  it("retries the failed events of the bot and reports how many", async () => {
    const user = userEvent.setup();
    const retry = { retried: 2, asked: [] as string[] };
    stubApi({
      channels: [{ ...bot, lastPolledAt: minutesAgo(1) }],
      me: botManager,
      retry,
    });
    render(<TelegramChannelPanel />);

    await openActions(user, "quiet_bot");
    await user.click(
      await menuItem(englishCopy["connectors.business.retryEvents"]),
    );
    expect(await screen.findByText(/Queued 2 retained events/)).toBeVisible();
    expect(retry.asked).toEqual([`/v1/channel-connections/${bot.id}/retry`]);
  });
});
