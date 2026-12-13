/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient } from "@tanstack/react-query";
import { act, cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Panel } from "../../design-system/panel";
import { ProviderList } from "../../design-system/providerrow";
import { en as englishCopy } from "../../i18n/en";
import { useMe } from "../../lib/session";
import { meFixture } from "../../testing/mefixture";
import { DispactBotRows, useChannelConnections } from "./connectors.telegram";
import {
  botManager,
  type ChannelConnection,
  DispactRows,
  menuItem,
  openActions,
  render,
  type StubOpts,
  stubApi,
  type User,
} from "./connectors.telegram.testkit";
import { TelegramChannelPanel } from "./connectors.telegramchannel";

// Shares the rows' cache entries, so it appears only once the grants and the
// bot list they read have both arrived.
function Settled() {
  const me = useMe();
  const channels = useChannelConnections();
  return me.isSuccess && channels.isSuccess ? <span>settled</span> : null;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// A workspace may hold more than one live bot, since nothing in the API forbids
// connecting a second one. A send refuses outright while it does. These rows
// are the only surface that can take one away again, so they show every one.
describe("the workspace bot rows", () => {
  const salesBot: ChannelConnection = {
    id: "018f3a1b-0000-7000-8000-0000000000d1",
    provider: "telegram",
    channelId: "555000111",
    channelLabel: "acme_sales_bot",
    status: "connected",
    version: 1,
  };
  const supportBot: ChannelConnection = {
    ...salesBot,
    id: "018f3a1b-0000-7000-8000-0000000000d2",
    channelId: "555000222",
    channelLabel: "acme_support_bot",
    status: "pending_approval",
  };
  const chatBot: ChannelConnection = {
    ...salesBot,
    id: "018f3a1b-0000-7000-8000-0000000000d3",
    provider: "dispact",
    channelId: "team-acme",
    channelLabel: "margince",
    address: "https://chat.example.com",
  };

  it("draws no row for a provider with no bot when not asked to offer setup", async () => {
    stubApi({ channels: [salesBot], me: botManager });
    render(
      <>
        <DispactRows />
        <Settled />
      </>,
    );
    await screen.findByText("settled");
    expect(screen.queryByTestId("dispact-connection")).toBeNull();
    expect(
      screen.queryByText(englishCopy["connectors.tile.notSetUp"]),
    ).toBeNull();
  });

  it("keeps a left-over bot removable when not asked to offer setup", async () => {
    const user = userEvent.setup();
    stubApi({
      channels: [{ ...chatBot, channelLabel: "old" }],
      me: botManager,
    });
    render(<DispactRows />);
    await openActions(user, "old");
    expect(await menuItem("Disconnect")).toBeVisible();
  });

  it("lists every connected bot, each with its own Disconnect", async () => {
    const user = userEvent.setup();
    stubApi({ channels: [salesBot, supportBot], me: botManager });
    render(<TelegramChannelPanel />);

    const rows = await screen.findAllByTestId("telegram-connection");
    expect(rows).toHaveLength(2);
    expect(within(rows[0]).getByText("@acme_sales_bot")).toBeVisible();
    expect(within(rows[1]).getByText("@acme_support_bot")).toBeVisible();
    // One shared Disconnect for two bots could only ever remove one of them,
    // which is the state an admin is here to escape.
    await openActions(user, "acme_support_bot");
    await user.click(await menuItem("Disconnect"));
    const dialog = await screen.findByRole("dialog", {
      name: "Disconnect @acme_support_bot?",
    });
    expect(dialog).toBeVisible();
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    await openActions(user, "acme_sales_bot");
    expect(await menuItem("Disconnect")).toBeVisible();
  });

  it("removes only the bot whose Disconnect was confirmed", async () => {
    const user = userEvent.setup();
    stubApi({ channels: [salesBot, supportBot], me: botManager });
    render(<TelegramChannelPanel />);

    await openActions(user, "acme_support_bot");
    await user.click(await menuItem("Disconnect"));
    const dialog = await screen.findByRole("dialog");
    await user.click(
      within(dialog).getByRole("button", { name: "Disconnect" }),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await waitFor(() =>
      expect(screen.getAllByTestId("telegram-connection")).toHaveLength(1),
    );
    expect(screen.getByText("@acme_sales_bot")).toBeVisible();
  });

  it("lands focus on the card's title once the bot is disconnected", async () => {
    const user = userEvent.setup();
    stubApi({ channels: [salesBot], me: botManager });
    render(<TelegramChannelPanel />);

    await openActions(user, "acme_sales_bot");
    await user.click(await menuItem("Disconnect"));
    const dialog = await screen.findByRole("dialog");
    await user.click(
      within(dialog).getByRole("button", { name: "Disconnect" }),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await waitFor(() =>
      expect(
        screen.getByRole("heading", {
          name: englishCopy["connectors.channel.telegram"],
        }),
      ).toHaveFocus(),
    );
  });

  it("returns focus to the bot's menu when the disconnect is cancelled", async () => {
    const user = userEvent.setup();
    stubApi({ channels: [salesBot], me: botManager });
    render(<TelegramChannelPanel />);

    await openActions(user, "acme_sales_bot");
    await user.click(await menuItem("Disconnect"));
    const dialog = await screen.findByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await waitFor(() =>
      expect(
        screen.getByRole("button", { name: "Actions for @acme_sales_bot" }),
      ).toHaveFocus(),
    );
  });

  it("opens the replace-token form on the bot whose menu was used", async () => {
    const user = userEvent.setup();
    stubApi({ channels: [salesBot, supportBot], me: botManager });
    render(<TelegramChannelPanel />);

    await openActions(user, "acme_support_bot");
    await user.click(
      await menuItem(englishCopy["connectors.telegramEditToken"]),
    );
    // The second bot is the pending one. The form showing its status proves it
    // bound to that row and not to the first.
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(/^Pending/)).toBeTruthy();
  });

  it("leads with Replace token once Telegram refuses the token", async () => {
    const user = userEvent.setup();
    stubApi({
      channels: [{ ...salesBot, status: "reauth_required" }],
      me: botManager,
    });
    render(<TelegramChannelPanel />);

    const row = await screen.findByTestId("telegram-connection");
    expect(
      within(row).getByRole("button", {
        name: englishCopy["connectors.telegramEditToken"],
      }),
    ).toBeVisible();
    await openActions(user, "acme_sales_bot");
    await menuItem(englishCopy["connectors.telegramSetup.check"]);
    expect(
      screen.getAllByRole("button", {
        name: englishCopy["connectors.telegramEditToken"],
      }),
    ).toHaveLength(1);
  });

  it.each([
    ["telegram", true],
    ["dispact", false],
  ] as const)(
    "says whether disconnecting the %s bot unlinks linked accounts",
    async (provider, unlinks) => {
      const user = userEvent.setup();
      stubApi({ channels: [{ ...salesBot, provider }], me: botManager });
      render(
        provider === "telegram" ? <TelegramChannelPanel /> : <DispactRows />,
      );
      await openActions(user, "acme_sales_bot");
      await user.click(await menuItem("Disconnect"));
      const dialog = await screen.findByRole("dialog");
      const warning = within(dialog).queryByText(
        englishCopy["connectors.telegramDisconnectUnlinks"],
      );
      expect(warning !== null).toBe(unlinks);
    },
  );

  it("opens the Dispact token form from its Set up row", async () => {
    const user = userEvent.setup();
    stubApi({ channels: [salesBot], me: botManager });
    render(<DispactRows offerSetUp />);
    await user.click(
      await screen.findByRole("button", { name: "Set up Dispact bot" }),
    );
    expect(
      await screen.findByRole("dialog", {
        name: englishCopy["connectors.bot.dispactModalTitle"],
      }),
    ).toBeVisible();
  });

  it("lands focus on the card's title once a bot connects from its Set up row", async () => {
    const user = userEvent.setup();
    stubApi({ channels: [], connects: chatBot, me: botManager });
    render(
      <Panel title="Company bots">
        <DispactRows offerSetUp />
      </Panel>,
    );
    await user.click(
      await screen.findByRole("button", { name: "Set up Dispact bot" }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.type(
      within(dialog).getByLabelText("Chat address *"),
      "https://chat.example.com",
    );
    await user.type(within(dialog).getByLabelText("Bot token *"), "gwapp_x");
    await user.click(within(dialog).getByRole("button", { name: "Connect" }));
    await screen.findByTestId("dispact-connection");
    await user.click(
      await within(dialog).findByRole("button", {
        name: englishCopy["webhooks.secret.done"],
      }),
    );
    await waitFor(() =>
      expect(
        screen.getByRole("heading", { name: "Company bots" }),
      ).toHaveFocus(),
    );
  });

  it("keeps a bot the server created through a failed refresh", async () => {
    const user = userEvent.setup();
    const server: StubOpts = {
      channels: [],
      connects: chatBot,
      me: botManager,
      refreshFailsAfterWrite: true,
    };
    stubApi(server);
    render(<DispactRows offerSetUp />);
    await user.click(
      await screen.findByRole("button", { name: "Set up Dispact bot" }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.type(
      within(dialog).getByLabelText("Chat address *"),
      "https://chat.example.com",
    );
    await user.type(within(dialog).getByLabelText("Bot token *"), "gwapp_x");
    await user.click(within(dialog).getByRole("button", { name: "Connect" }));
    await user.click(
      await within(dialog).findByRole("button", {
        name: englishCopy["webhooks.secret.done"],
      }),
    );
    // The refresh after the write has failed before the row is judged.
    await waitFor(() => expect(server.failedReads).toBeGreaterThan(0));
    expect(await screen.findByTestId("dispact-connection")).toBeVisible();
    expect(
      screen.queryByRole("button", { name: "Set up Dispact bot" }),
    ).toBeNull();
  });

  it("keeps a token the server accepted through a failed refresh", async () => {
    const user = userEvent.setup();
    stubApi({
      channels: [{ ...salesBot, status: "reauth_required" }],
      renews: salesBot,
      me: botManager,
      refreshFailsAfterWrite: true,
    });
    render(<TelegramChannelPanel />);
    const row = await screen.findByTestId("telegram-connection");
    const replace = { name: englishCopy["connectors.telegramEditToken"] };
    await user.click(within(row).getByRole("button", replace));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Bot token *"), "123:new");
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["connectors.telegramReplaceCta"],
      }),
    );
    await user.click(
      await within(dialog).findByRole("button", {
        name: englishCopy["webhooks.secret.done"],
      }),
    );
    expect(await screen.findByRole("alert")).toBeVisible();
    expect(within(row).queryByRole("button", replace)).toBeNull();
  });

  it("shows the bot a replacement token names through a failed refresh", async () => {
    const user = userEvent.setup();
    stubApi({
      channels: [
        {
          ...salesBot,
          status: "reauth_required",
          lastPolledAt: "2026-03-02T09:00:00Z",
          lastUpdateAt: "2026-03-02T08:30:00Z",
        },
      ],
      renews: {
        ...salesBot,
        channelId: "555000999",
        channelLabel: "acme_new_bot",
        lastPolledAt: null,
        lastUpdateAt: null,
      },
      me: botManager,
      refreshFailsAfterWrite: true,
    });
    render(<TelegramChannelPanel />);
    const row = await screen.findByTestId("telegram-connection");
    await user.click(
      within(row).getByRole("button", {
        name: englishCopy["connectors.telegramEditToken"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.type(
      within(dialog).getByLabelText("Bot token *"),
      "555000999:new",
    );
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["connectors.telegramReplaceCta"],
      }),
    );
    await user.click(
      await within(dialog).findByRole("button", {
        name: englishCopy["webhooks.secret.done"],
      }),
    );
    expect(await screen.findByRole("alert")).toBeVisible();
    expect(within(row).getByText(/acme_new_bot/)).toBeVisible();
    expect(within(row).queryByText(/acme_sales_bot/)).toBeNull();
    // The old bot's polling times are not the new bot's.
    expect(within(row).queryByText(/Last checked for messages/)).toBeNull();
    expect(within(row).queryByText(/Last update/)).toBeNull();
  });

  it("shows the Set up row without its verb to a reader who may not create", async () => {
    stubApi({
      me: meFixture({
        allow: { channel_connection: ["read", "update", "delete"] },
      }),
    });
    render(
      <>
        <DispactRows offerSetUp />
        <Settled />
      </>,
    );
    expect(
      await screen.findByText(englishCopy["connectors.bot.dispactEmptyNote"]),
    ).toBeVisible();
    await screen.findByText("settled");
    expect(screen.queryByRole("button", { name: /^Set up/ })).toBeNull();
  });

  // The seeded rep reads the bot and may change none of it. The row stays, and
  // the menu is withheld because the server would refuse every item.
  it.each([
    [
      "a reader without write grants",
      meFixture({ roles: ["rep"], allow: { channel_connection: ["read"] } }),
    ],
    [
      "a read seat whose role grants every verb",
      meFixture({
        seat: "read",
        allow: { channel_connection: ["read", "create", "update", "delete"] },
      }),
    ],
  ])("gives %s the roster and no verbs", async (_, me) => {
    stubApi({ channels: [chatBot], me });
    render(
      <>
        <DispactRows />
        <Settled />
      </>,
    );
    const row = await screen.findByTestId("dispact-connection");
    await screen.findByText("settled");
    expect(within(row).getByText("@margince")).toBeVisible();
    expect(within(row).queryByRole("button")).toBeNull();
    expect(
      screen.getByText(englishCopy["connectors.telegramReadOnly"]),
    ).toBeVisible();
  });

  it("gates each menu item on its own grant", async () => {
    const user = userEvent.setup();
    stubApi({
      channels: [salesBot],
      me: meFixture({ allow: { channel_connection: ["read", "update"] } }),
    });
    render(<TelegramChannelPanel />);
    await openActions(user, "acme_sales_bot");
    expect(
      await menuItem(englishCopy["connectors.telegramEditToken"]),
    ).toBeVisible();
    expect(
      screen.getByRole("button", {
        name: englishCopy["connectors.telegramSetup.check"],
      }),
    ).toBeVisible();
    expect(screen.queryByRole("button", { name: "Disconnect" })).toBeNull();
    expect(
      screen.queryByText(englishCopy["connectors.telegramReadOnly"]),
    ).toBeNull();
  });

  it("says why a Set up row offers nothing to a reader who may not create a bot", async () => {
    stubApi({
      channels: [],
      me: meFixture({
        allow: { channel_connection: ["read", "update", "delete"] },
      }),
    });
    render(
      <>
        <TelegramChannelPanel />
        <Settled />
      </>,
    );
    await screen.findByText("settled");
    expect(screen.queryByRole("button", { name: /^Set up/ })).toBeNull();
    expect(
      await screen.findByText(englishCopy["connectors.telegramReadOnly"]),
    ).toBeVisible();
  });

  // No channels on this deployment withholds the verbs from an admin too: the
  // row says the installation is the reason, not the reader's grants.
  it("marks the bot not available on an installation without channels", async () => {
    stubApi({ channelsNotConfigured: true, me: botManager });
    render(
      <>
        <DispactRows offerSetUp />
        <Settled />
      </>,
    );
    expect(
      await screen.findByText(englishCopy["connectors.channel.unavailable"]),
    ).toBeVisible();
    expect(
      screen.getByText(englishCopy["connectors.channel.unavailableReason"]),
    ).toBeVisible();
    // Absence proves nothing while /me is in flight, when every grant is false.
    await screen.findByText("settled");
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("shows the Dispact card's failed first read of the bots, with Retry", async () => {
    stubApi({ channelsFail: true, me: botManager });
    render(
      <ProviderList>
        <DispactBotRows setUpFacts="connectors.bot.dispactEmptyNote" />
      </ProviderList>,
    );
    expect(
      await screen.findByRole("button", { name: englishCopy["common.retry"] }),
    ).toBeVisible();
    expect(screen.getByRole("alert")).toBeVisible();
  });

  it("draws each bot among its own provider's rows", async () => {
    stubApi({ channels: [salesBot, chatBot], me: botManager });
    render(
      <>
        <TelegramChannelPanel />
        <DispactRows offerSetUp />
      </>,
    );
    const telegramRow = await screen.findByTestId("telegram-connection");
    const dispactRow = await screen.findByTestId("dispact-connection");
    expect(within(telegramRow).getByText("@acme_sales_bot")).toBeVisible();
    expect(within(dispactRow).getByText("@margince")).toBeVisible();
    expect(
      within(dispactRow).getByText("https://chat.example.com"),
    ).toBeVisible();
    expect(screen.getAllByTestId("telegram-connection")).toHaveLength(1);
    expect(
      screen.queryByRole("button", { name: "Set up Dispact bot" }),
    ).toBeNull();
  });
});

describe("a stopped Telegram bot", () => {
  const bot: ChannelConnection = {
    id: "018f3a1b-0000-7000-8000-0000000000e1",
    provider: "telegram",
    channelId: "555000333",
    channelLabel: "acme_bot",
    status: "connected",
    version: 1,
  };
  const setup = {
    tokenAccepted: true,
    botUsername: "acme_bot",
    businessMode: true,
    webhookRegistered: false,
    pendingUpdates: 0,
  };

  async function openCheck(user: User) {
    await openActions(user, "acme_bot");
    await user.click(
      await menuItem(englishCopy["connectors.telegramSetup.check"]),
    );
    return screen.findByRole("dialog");
  }

  it.each([
    ["error", "connectors.telegramRivalReason"],
    ["reauth_required", "connectors.telegramTokenReason"],
  ] as const)(
    "says why a %s bot stopped and what to do",
    async (status, reason) => {
      stubApi({ channels: [{ ...bot, status }], me: botManager });
      render(<TelegramChannelPanel />);

      const row = await screen.findByTestId("telegram-connection");
      expect(within(row).getByText(englishCopy[reason])).toBeVisible();
    },
  );

  it("gives a polling bot no reason line", async () => {
    stubApi({ channels: [bot], me: botManager });
    render(<TelegramChannelPanel />);

    const row = await screen.findByTestId("telegram-connection");
    expect(
      within(row).queryByText(englishCopy["connectors.telegramRivalReason"]),
    ).toBeNull();
  });

  it("gives a Dispact bot no Telegram reason and no setup check", async () => {
    const user = userEvent.setup();
    stubApi({
      channels: [{ ...bot, provider: "dispact", status: "error" }],
      me: botManager,
    });
    render(<DispactRows />);

    const row = await screen.findByTestId("dispact-connection");
    expect(
      within(row).queryByText(englishCopy["connectors.telegramRivalReason"]),
    ).toBeNull();
    await openActions(user, "acme_bot");
    await menuItem("Disconnect");
    expect(
      screen.queryByRole("button", {
        name: englishCopy["connectors.telegramSetup.check"],
      }),
    ).toBeNull();
  });

  it("says a Dispact bot's token was refused, and how to replace it", async () => {
    stubApi({
      channels: [{ ...bot, provider: "dispact", status: "reauth_required" }],
      me: botManager,
    });
    render(<DispactRows />);

    const row = await screen.findByTestId("dispact-connection");
    expect(
      within(row).getByText(englishCopy["connectors.botTokenReason"]),
    ).toBeVisible();
    expect(
      within(row).getByText(englishCopy["connectors.business.attention"]),
    ).toBeVisible();
  });

  it("says a polling bot could not file what it received", async () => {
    stubApi({ channels: [{ ...bot, failedEvents: true }], me: botManager });
    render(<TelegramChannelPanel />);

    const row = await screen.findByTestId("telegram-connection");
    expect(
      within(row).getByText(englishCopy["connectors.telegramFailedEvents"]),
    ).toBeVisible();
    expect(
      within(row).getByText(englishCopy["connectors.business.attention"]),
    ).toBeVisible();
    expect(
      within(row).queryByText(englishCopy["connectors.statusConnected"]),
    ).toBeNull();
  });

  it("opens Check setup with the row's reason, then what Telegram said", async () => {
    const user = userEvent.setup();
    stubApi({
      channels: [{ ...bot, status: "error" }],
      me: botManager,
      setup: { ...setup, webhookRegistered: true },
    });
    render(<TelegramChannelPanel />);

    const dialog = await openCheck(user);
    expect(
      await within(dialog).findByText(
        englishCopy["connectors.telegramSetup.webhookSet"],
      ),
    ).toBeVisible();
    expect(within(dialog).getAllByRole("listitem")[0]).toHaveTextContent(
      englishCopy["connectors.telegramRivalReason"],
    );
    expect(
      within(dialog).getByText(
        englishCopy["connectors.telegramSetup.tokenOk"].replace(
          "{username}",
          "acme_bot",
        ),
      ),
    ).toBeVisible();
  });

  it("leads with the reason once the poller parks the bot during the check", async () => {
    const user = userEvent.setup();
    const opts: StubOpts = { channels: [bot], me: botManager, setup };
    stubApi(opts);
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    render(<TelegramChannelPanel />, client);

    const dialog = await openCheck(user);
    await within(dialog).findByText(
      englishCopy["connectors.telegramSetup.webhookNone"],
    );
    expect(
      within(dialog).queryByText(englishCopy["connectors.telegramRivalReason"]),
    ).toBeNull();

    opts.channels = [{ ...bot, status: "error" }];
    await act(() =>
      client.invalidateQueries({ queryKey: ["channel-connections"] }),
    );
    expect(
      await within(dialog).findByText(
        englishCopy["connectors.telegramRivalReason"],
      ),
    ).toBeVisible();
  });

  it("keeps the check open when a refresh of the list fails", async () => {
    const user = userEvent.setup();
    const opts: StubOpts = {
      channels: [{ ...bot, status: "error" }],
      me: botManager,
      setup,
    };
    stubApi(opts);
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    render(<TelegramChannelPanel />, client);

    const dialog = await openCheck(user);
    await within(dialog).findByText(
      englishCopy["connectors.telegramRivalReason"],
    );

    opts.channelsFail = true;
    await act(() =>
      client.refetchQueries({ queryKey: ["channel-connections"] }),
    );
    expect(await screen.findByRole("alert")).toBeVisible();
    expect(screen.getByRole("dialog")).toBeVisible();
    expect(
      within(dialog).getByText(englishCopy["connectors.telegramRivalReason"]),
    ).toBeVisible();
  });
});
