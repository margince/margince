/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  bot,
  copy,
  type FakeServer,
  fakeServer,
  mountWith,
  pendingLink,
} from "./connectors.addchannel.testkit";
import { TelegramChannelPanel } from "./connectors.telegramchannel";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function mount(server: FakeServer) {
  return mountWith(server, <TelegramChannelPanel />);
}

// Every path the panel has read so far, through the fake server's fetch.
function readPaths(): string[] {
  return vi
    .mocked(fetch)
    .mock.calls.map(([request]) =>
      new URL(
        request instanceof Request ? request.url : String(request),
      ).pathname.replace(/^\/v1/, ""),
    );
}

const businessList = "/channel-connections/telegram-business";

describe("the Telegram channel card", () => {
  it("offers the bot first and locks Telegram Business behind it", async () => {
    mount(fakeServer());
    expect(
      await screen.findByRole("button", { name: "Set up Telegram bot" }),
    ).toBeEnabled();
    const business = screen.getByRole("button", {
      name: "Set up Telegram Business",
    });
    expect(business).toBeDisabled();
    expect(business).toHaveAccessibleDescription(
      copy("connectors.channel.businessLocked"),
    );
    expect(
      screen.queryByRole("heading", {
        name: copy("connectors.channel.businessGroup"),
      }),
    ).toBeNull();
    expect(readPaths()).not.toContain(businessList);
  });

  it("opens the add-channel steps at the bot and reads the list again on close", async () => {
    const { user } = mount(fakeServer());
    await user.click(
      await screen.findByRole("button", { name: "Set up Telegram bot" }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: copy("connectors.telegramTitle"),
    });
    expect(
      within(dialog).getByRole("list", { name: copy("addChannel.progress") }),
    ).toBeVisible();
    const reads = readPaths().filter((p) => p === "/channel-connections");

    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await waitFor(() =>
      expect(
        readPaths().filter((p) => p === "/channel-connections").length,
      ).toBeGreaterThan(reads.length),
    );
  });

  it("lists the Business accounts under a connected bot", async () => {
    mount(fakeServer({ bots: [bot], links: [pendingLink] }));
    expect(
      await screen.findByRole("heading", {
        name: copy("connectors.channel.businessGroup"),
      }),
    ).toBeVisible();
    const row = await screen.findByTestId("telegram-business-connection");
    expect(within(row).getByText(pendingLink.ownerLabel)).toBeVisible();
    expect(
      screen.queryByRole("button", { name: "Set up Telegram Business" }),
    ).toBeNull();
  });

  it("opens the add-channel steps at the account from the Business Set up row", async () => {
    const { user } = mount(fakeServer({ bots: [bot] }));
    await user.click(
      await screen.findByRole("button", { name: "Set up Telegram Business" }),
    );
    expect(
      await screen.findByRole("dialog", {
        name: copy("addChannel.account.name"),
      }),
    ).toBeVisible();
  });

  it("shows the Set up rows without verbs to a reader who may not create", async () => {
    mount(fakeServer({ grants: { channel_connection: ["read", "update"] } }));
    expect(
      await screen.findByText(copy("connectors.channel.botFact")),
    ).toBeVisible();
    expect(
      screen.getByText(copy("connectors.channel.businessFact")),
    ).toBeVisible();
    expect(screen.queryByRole("button", { name: /^Set up/ })).toBeNull();
    expect(
      screen.queryByText(copy("connectors.channel.businessLocked")),
    ).toBeNull();
  });

  it("marks the bot not available on an installation without channels", async () => {
    mount(fakeServer({ bots: "off" }));
    expect(
      await screen.findByText(copy("connectors.channel.unavailable")),
    ).toBeVisible();
    expect(
      screen.getByText(copy("connectors.channel.unavailableReason")),
    ).toBeVisible();
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.queryByText(copy("connectors.tgbiz.title"))).toBeNull();
  });

  // The account lists answer 403 without channel_connection:update, so the
  // card says who sees them instead of asking for them.
  it.each([
    ["delete but not update", ["read", "delete"]],
    ["neither verb", ["read"]],
  ] as const)(
    "withholds the accounts from a reader who may %s",
    async (_, verbs) => {
      mount(
        fakeServer({
          bots: [bot],
          grants: { channel_connection: [...verbs] },
        }),
      );
      expect(
        await screen.findByText(copy("connectors.channel.withheld")),
      ).toBeVisible();
      expect(
        screen.getByRole("heading", {
          name: copy("connectors.channel.telegram"),
        }),
      ).toBeVisible();
      expect(screen.queryByTestId("telegram-connection")).toBeNull();
      expect(screen.queryByRole("button")).toBeNull();
      expect(readPaths()).not.toContain(businessList);
    },
  );
});
