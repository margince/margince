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
    const bot = await screen.findByRole("button", {
      name: "Set up Telegram bot",
    });
    expect(bot).toBeEnabled();
    const business = screen.getByRole("button", {
      name: "Set up Telegram Business",
    });
    expect(
      bot.compareDocumentPosition(business) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(business).toHaveAttribute("aria-disabled", "true");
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

  it("returns focus to the bot's Set up row when the steps close unconnected", async () => {
    const { user } = mount(fakeServer());
    const setUp = await screen.findByRole("button", {
      name: "Set up Telegram bot",
    });
    await user.click(setUp);
    await screen.findByRole("dialog");
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(setUp).toHaveFocus();
  });

  it("lands focus on the card's title once the steps connect the bot", async () => {
    const { user } = mount(fakeServer());
    await user.click(
      await screen.findByRole("button", { name: "Set up Telegram bot" }),
    );
    const steps = await screen.findByRole("dialog", {
      name: copy("connectors.telegramTitle"),
    });
    await user.click(
      within(steps).getByRole("button", { name: copy("addChannel.bot.paste") }),
    );
    const form = await screen.findByRole("dialog", {
      name: copy("connectors.telegramModalTitle"),
    });
    await user.type(within(form).getByLabelText("Bot token *"), "555:AA-x");
    await user.click(
      within(form).getByRole("button", {
        name: copy("connectors.telegramSubmitCta"),
      }),
    );
    await user.click(
      await within(form).findByRole("button", {
        name: copy("webhooks.secret.done"),
      }),
    );
    await screen.findByTestId("telegram-connection");
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await waitFor(() =>
      expect(
        screen.getByRole("heading", {
          name: copy("connectors.channel.telegram"),
        }),
      ).toHaveFocus(),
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

  it("gives a reader who may create but not update the bot's own token form, and the locked Business row no reason", async () => {
    const { user } = mount(
      fakeServer({ grants: { channel_connection: ["read", "create"] } }),
    );
    expect(
      await screen.findByText(copy("connectors.channel.businessFact")),
    ).toBeVisible();
    expect(
      screen.queryByText(copy("connectors.channel.businessLocked")),
    ).toBeNull();
    await user.click(
      await screen.findByRole("button", { name: "Set up Telegram bot" }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: copy("connectors.telegramModalTitle"),
    });
    expect(
      within(dialog).queryByRole("list", { name: copy("addChannel.progress") }),
    ).toBeNull();
  });

  it("gives a reader who may create and update the guided steps and says why Business waits", async () => {
    const { user } = mount(fakeServer());
    const business = await screen.findByRole("button", {
      name: "Set up Telegram Business",
    });
    expect(business.closest(".provider-row")).toHaveTextContent(
      copy("connectors.channel.businessLocked"),
    );
    await user.click(
      await screen.findByRole("button", { name: "Set up Telegram bot" }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: copy("connectors.telegramTitle"),
    });
    expect(
      within(dialog).getByRole("list", { name: copy("addChannel.progress") }),
    ).toBeVisible();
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

  // The Business list answers 403 without channel_connection:update, so the
  // group says who sees it. The bot list answers any reader, so a bot stays
  // removable.
  it.each([
    ["delete but not update", ["read", "delete"]],
    ["neither verb", ["read"]],
  ] as const)(
    "shows the bot and withholds the Business group from a reader who may %s",
    async (_, verbs) => {
      mount(
        fakeServer({ bots: [bot], grants: { channel_connection: [...verbs] } }),
      );
      const row = await screen.findByTestId("telegram-connection");
      expect(within(row).getByText(`@${bot.channelLabel}`)).toBeVisible();
      expect(
        screen.getByRole("heading", {
          name: copy("connectors.channel.businessGroup"),
        }),
      ).toBeVisible();
      expect(
        await screen.findByText(copy("connectors.channel.withheld")),
      ).toBeVisible();
      expect(screen.queryByTestId("telegram-business-connection")).toBeNull();
      expect(readPaths()).not.toContain(businessList);
    },
  );

  const botMenu = copy("table.rowActions", { name: `@${bot.channelLabel}` });

  it("offers a reader who may delete but not update only Disconnect in the bot's menu", async () => {
    const { user } = mount(
      fakeServer({
        bots: [bot],
        grants: { channel_connection: ["read", "delete"] },
      }),
    );
    const row = await screen.findByTestId("telegram-connection");
    const trigger = await within(row).findByRole("button", { name: botMenu });
    await user.click(trigger);
    const menu = document.getElementById(
      trigger.getAttribute("aria-controls") ?? "",
    );
    if (!menu) throw new Error("the bot's menu drew no panel");
    expect(
      within(menu)
        .getAllByRole("button")
        .map((item) => item.textContent),
    ).toEqual([copy("connectors.disconnect")]);
  });

  it("gives the bot no menu for a reader who may neither update nor delete", async () => {
    mount(
      fakeServer({ bots: [bot], grants: { channel_connection: ["read"] } }),
    );
    const row = await screen.findByTestId("telegram-connection");
    await screen.findByText(copy("connectors.channel.withheld"));
    expect(within(row).queryByRole("button", { name: botMenu })).toBeNull();
  });
});
