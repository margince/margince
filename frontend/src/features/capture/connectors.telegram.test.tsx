/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  render as rtlRender,
  screen,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { pickOption } from "../../design-system/select-testing";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { useMe } from "../../lib/session";
import { meFixture } from "../../testing/mefixture";
import { WorkspaceBotPanel } from "./connectors.telegram";

type ChannelConnection = components["schemas"]["ChannelConnection"];

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

type StubOpts = {
  channels?: ChannelConnection[];
  /** Answer with the 503 of a deployment that serves no messaging channels. */
  channelsNotConfigured?: boolean;
  /** The session GET /me answers; unset, an admin holding no object grants. */
  me?: components["schemas"]["MeResponse"];
  /** Answer the list with a server error, as a failed refresh does. */
  channelsFail?: boolean;
  /** What GET /channel-connections/{id}/setup answers. */
  setup?: components["schemas"]["TelegramBotSetup"];
  /** What POST /channel-connections/{id}/retry answers; the ids it was asked for land in `retried`. */
  retry?: { retried: number; asked: string[] };
  /** What GET /legal-entities answers. */
  entities?: components["schemas"]["LegalEntity"][];
  /** The path and body of each PUT /channel-connections/{id}/legal-entity. */
  chosenEntities?: unknown[];
};

function stubApi(opts: StubOpts) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const path = new URL(request.url).pathname;
      if (path.endsWith("/channel-connections") && request.method === "GET") {
        if (opts.channelsFail) {
          return jsonResponse({ code: "internal" }, 500);
        }
        if (opts.channelsNotConfigured) {
          return jsonResponse(
            { code: "channel_connections_not_configured" },
            503,
          );
        }
        return jsonResponse({ data: opts.channels ?? [] });
      }
      if (path.endsWith("/retry") && opts.retry) {
        opts.retry.asked.push(path);
        return jsonResponse({ retried: opts.retry.retried });
      }
      if (path.endsWith("/setup") && opts.setup) {
        return jsonResponse(opts.setup);
      }
      if (path.endsWith("/legal-entities") && opts.entities) {
        return jsonResponse({ data: opts.entities });
      }
      if (path.endsWith("/legal-entity") && request.method === "PUT") {
        const body = await request.json();
        opts.chosenEntities?.push({ path, ...body });
        return jsonResponse({
          ...opts.channels?.[0],
          legalEntityId: body.legalEntityId,
        });
      }
      if (path.endsWith("/me") && request.method === "GET") {
        return jsonResponse(opts.me ?? meFixture({}));
      }
      throw new Error(`unstubbed: ${request.method} ${path}`);
    }),
  );
}

function render(ui: ReactNode) {
  return rtlRender(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

// Shares the panel's cache entry, so it appears only once the grants it reads
// have arrived.
function SessionSettled() {
  return useMe().isSuccess ? <span>session settled</span> : null;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// A workspace may hold more than one live bot, since nothing in the API forbids
// connecting a second one. A send refuses outright while it does. This panel is
// the only surface that can take one away again, so it has to show every one it
// is handed.
describe("the Telegram connector panel", () => {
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
  const botManager = meFixture({
    allow: { channel_connection: ["read", "create", "update", "delete"] },
  });

  it("draws no panel for a provider with no bot when asked to draw only a bot that exists", async () => {
    stubApi({ channels: [salesBot], me: botManager });
    render(
      <>
        <WorkspaceBotPanel provider="dispact" onlyWhenConnected />
        <SessionSettled />
      </>,
    );
    await screen.findByText("session settled");
    expect(screen.queryByRole("region", { name: "Dispact bot" })).toBeNull();
  });

  it("draws the panel of a left-over bot when asked to draw only a bot that exists", async () => {
    stubApi({
      channels: [{ ...salesBot, provider: "dispact", channelLabel: "old" }],
      me: botManager,
    });
    render(<WorkspaceBotPanel provider="dispact" onlyWhenConnected />);
    expect(
      await screen.findByRole("button", { name: "Disconnect" }),
    ).toBeVisible();
  });

  it("lists every connected bot, each with its own Disconnect", async () => {
    stubApi({ channels: [salesBot, supportBot], me: botManager });
    render(<WorkspaceBotPanel provider="telegram" />);

    // One SettingRow per bot. The roster is a list of decisions now. A bot is
    // identified by its own row rather than by an <li> from the list wrapper.
    const rows = await screen.findAllByTestId("telegram-connection");
    expect(rows.length).toBe(2);
    expect(within(rows[0]).getByText("@acme_sales_bot")).toBeTruthy();
    expect(within(rows[1]).getByText("@acme_support_bot")).toBeTruthy();
    // One shared Disconnect for two bots could only ever remove one of them,
    // which is the state an admin is here to escape.
    for (const row of rows) {
      expect(
        within(row).getByRole("button", { name: "Disconnect" }),
      ).toBeTruthy();
    }
  });

  it("opens the replace-token form on the bot whose row was clicked", async () => {
    stubApi({ channels: [salesBot, supportBot], me: botManager });
    render(<WorkspaceBotPanel provider="telegram" />);

    const rows = await screen.findAllByTestId("telegram-connection");
    await userEvent.click(
      within(rows[1]).getByRole("button", {
        name: englishCopy["connectors.telegramEditToken"],
      }),
    );
    // The second bot is the pending one. The form showing its status proves it
    // bound to that row and not to the first.
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).getByText(/^Pending/)).toBeTruthy();
  });

  it.each([
    ["telegram", true],
    ["dispact", false],
  ] as const)(
    "says whether disconnecting the %s bot unlinks linked accounts",
    async (provider, unlinks) => {
      stubApi({ channels: [{ ...salesBot, provider }], me: botManager });
      const user = userEvent.setup();
      render(<WorkspaceBotPanel provider={provider} />);
      const [row] = await screen.findAllByTestId(`${provider}-connection`);
      await user.click(within(row).getByRole("button", { name: "Disconnect" }));
      const dialog = await screen.findByRole("dialog");
      const warning = within(dialog).queryByText(
        englishCopy["connectors.telegramDisconnectUnlinks"],
      );
      expect(warning !== null).toBe(unlinks);
    },
  );

  const readOnlyNote =
    "Only an administrator or operations user can connect or change the bot.";

  it("offers the connect verb to a reader who holds channel_connection:create", async () => {
    stubApi({
      me: meFixture({ allow: { channel_connection: ["read", "create"] } }),
    });
    render(<WorkspaceBotPanel provider="telegram" />);
    expect(await screen.findByTestId("telegram-connect")).toBeTruthy();
    expect(screen.queryByText(readOnlyNote)).toBeNull();
  });

  // The seeded rep reads the bot and may change none of it. Three buttons the
  // server would refuse are withheld, and the line says who can act instead.
  it("gives a reader without write grants the roster and the reason, no verbs", async () => {
    stubApi({
      channels: [salesBot],
      me: meFixture({
        roles: ["rep"],
        allow: { channel_connection: ["read"] },
      }),
    });
    render(<WorkspaceBotPanel provider="telegram" />);
    expect(await screen.findByText(readOnlyNote)).toBeTruthy();
    const row = screen.getByTestId("telegram-connection");
    expect(within(row).getByText("@acme_sales_bot")).toBeTruthy();
    expect(within(row).queryByRole("button")).toBeNull();
    expect(row.querySelector(".provider-row-actions")).toBeNull();
  });

  it("tells a reader with no bot and no way to connect one who can", async () => {
    stubApi({
      me: meFixture({
        roles: ["rep"],
        allow: { channel_connection: ["read"] },
      }),
    });
    render(<WorkspaceBotPanel provider="telegram" />);
    // The panel is its own tab, so a blank one would read as a broken page.
    expect(await screen.findByText(readOnlyNote)).toBeTruthy();
    expect(
      await screen.findByText(englishCopy["connectors.telegramEmptyTitle"]),
    ).toBeTruthy();
    expect(screen.queryByTestId("telegram-connect")).toBeNull();
  });

  it("withholds every verb from a read seat even when the role grants them", async () => {
    stubApi({
      channels: [salesBot],
      me: meFixture({
        seat: "read",
        allow: { channel_connection: ["read", "create", "update", "delete"] },
      }),
    });
    render(<WorkspaceBotPanel provider="telegram" />);
    expect(await screen.findByText(readOnlyNote)).toBeTruthy();
    expect(
      within(screen.getByTestId("telegram-connection")).queryByRole("button"),
    ).toBeNull();
  });

  it("gates each row verb on its own grant", async () => {
    stubApi({
      channels: [salesBot],
      me: meFixture({ allow: { channel_connection: ["read", "update"] } }),
    });
    render(<WorkspaceBotPanel provider="telegram" />);
    const row = await screen.findByTestId("telegram-connection");
    expect(
      await within(row).findByRole("button", {
        name: englishCopy["connectors.telegramEditToken"],
      }),
    ).toBeTruthy();
    expect(
      within(row).queryByRole("button", { name: "Disconnect" }),
    ).toBeNull();
    expect(screen.queryByText(readOnlyNote)).toBeNull();
  });

  // No channels on this deployment withholds the verbs from an admin too. The
  // seat is then not the reason, and the read-only line would misdirect a rep.
  it("lets the not-configured notice speak alone when neither applies", async () => {
    stubApi({
      channelsNotConfigured: true,
      me: meFixture({
        roles: ["rep"],
        allow: { channel_connection: ["read"] },
      }),
    });
    render(
      <>
        <WorkspaceBotPanel provider="telegram" />
        <SessionSettled />
      </>,
    );
    expect(
      await screen.findByText(englishCopy["connectors.telegramNotConfigured"]),
    ).toBeTruthy();
    // Absence proves nothing while /me is in flight, when every grant is false.
    await screen.findByText("session settled");
    expect(screen.queryByText(readOnlyNote)).toBeNull();
  });

  it("draws each bot in its own provider's panel", async () => {
    const chatBot: ChannelConnection = {
      ...salesBot,
      id: "018f3a1b-0000-7000-8000-0000000000d3",
      provider: "dispact",
      channelId: "team-acme",
      channelLabel: "margince",
      address: "https://chat.example.com",
    };
    stubApi({ channels: [salesBot, chatBot], me: botManager });
    render(
      <>
        <WorkspaceBotPanel provider="telegram" />
        <WorkspaceBotPanel provider="dispact" />
      </>,
    );
    const telegramRow = await screen.findByTestId("telegram-connection");
    const dispactRow = await screen.findByTestId("dispact-connection");
    expect(within(telegramRow).getByText("@acme_sales_bot")).toBeTruthy();
    expect(within(dispactRow).getByText("@margince")).toBeTruthy();
    expect(
      within(dispactRow).getByText("https://chat.example.com"),
    ).toBeTruthy();
    expect(screen.getAllByTestId("telegram-connection")).toHaveLength(1);
    expect(screen.queryByTestId("dispact-connect")).toBeNull();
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
  const botManager = meFixture({
    allow: { channel_connection: ["read", "create", "update", "delete"] },
  });

  it.each([
    ["error", "connectors.telegramRivalReason"],
    ["reauth_required", "connectors.telegramTokenReason"],
  ] as const)(
    "says why a %s bot stopped and what to do",
    async (status, reason) => {
      stubApi({ channels: [{ ...bot, status }], me: botManager });
      render(<WorkspaceBotPanel provider="telegram" />);

      const row = await screen.findByTestId("telegram-connection");
      expect(within(row).getByText(englishCopy[reason])).toBeVisible();
    },
  );

  it("gives a polling bot no reason line", async () => {
    stubApi({ channels: [bot], me: botManager });
    render(<WorkspaceBotPanel provider="telegram" />);

    const row = await screen.findByTestId("telegram-connection");
    expect(
      within(row).queryByText(englishCopy["connectors.telegramRivalReason"]),
    ).toBeNull();
  });

  it("gives a Dispact bot no Telegram reason", async () => {
    stubApi({
      channels: [{ ...bot, provider: "dispact", status: "error" }],
      me: botManager,
    });
    render(<WorkspaceBotPanel provider="dispact" />);

    const row = await screen.findByTestId("dispact-connection");
    expect(
      within(row).queryByText(englishCopy["connectors.telegramRivalReason"]),
    ).toBeNull();
    expect(
      within(row).queryByRole("button", {
        name: englishCopy["connectors.telegramSetup.check"],
      }),
    ).toBeNull();
  });

  it("opens Check setup with the row's reason, then what Telegram said", async () => {
    const user = userEvent.setup();
    stubApi({
      channels: [{ ...bot, status: "error" }],
      me: botManager,
      setup: {
        tokenAccepted: true,
        botUsername: "acme_bot",
        businessMode: true,
        webhookRegistered: true,
        pendingUpdates: 0,
      },
    });
    render(<WorkspaceBotPanel provider="telegram" />);

    const row = await screen.findByTestId("telegram-connection");
    await user.click(
      await within(row).findByRole("button", {
        name: englishCopy["connectors.telegramSetup.check"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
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
    const opts: StubOpts = {
      channels: [bot],
      me: botManager,
      setup: {
        tokenAccepted: true,
        botUsername: "acme_bot",
        businessMode: true,
        webhookRegistered: false,
        pendingUpdates: 0,
      },
    };
    stubApi(opts);
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    rtlRender(
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">
          <WorkspaceBotPanel provider="telegram" />
        </LocaleProvider>
      </QueryClientProvider>,
    );

    const row = await screen.findByTestId("telegram-connection");
    await user.click(
      await within(row).findByRole("button", {
        name: englishCopy["connectors.telegramSetup.check"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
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
      setup: {
        tokenAccepted: true,
        botUsername: "acme_bot",
        businessMode: true,
        webhookRegistered: false,
        pendingUpdates: 0,
      },
    };
    stubApi(opts);
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    rtlRender(
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">
          <WorkspaceBotPanel provider="telegram" />
        </LocaleProvider>
      </QueryClientProvider>,
    );

    const row = await screen.findByTestId("telegram-connection");
    await user.click(
      await within(row).findByRole("button", {
        name: englishCopy["connectors.telegramSetup.check"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
    await within(dialog).findByText(
      englishCopy["connectors.telegramRivalReason"],
    );

    opts.channelsFail = true;
    await act(() =>
      client.refetchQueries({ queryKey: ["channel-connections"] }),
    );
    expect(await screen.findByText(englishCopy["common.error"])).toBeVisible();
    expect(screen.getByRole("dialog")).toBeVisible();
    expect(
      within(dialog).getByText(englishCopy["connectors.telegramRivalReason"]),
    ).toBeVisible();
  });

  it("offers no Check setup to a reader who may not change the bot", async () => {
    stubApi({
      channels: [bot],
      me: meFixture({ allow: { channel_connection: ["read", "delete"] } }),
    });
    render(<WorkspaceBotPanel provider="telegram" />);

    const row = await screen.findByTestId("telegram-connection");
    await within(row).findByRole("button", { name: "Disconnect" });
    expect(
      within(row).queryByRole("button", {
        name: englishCopy["connectors.telegramSetup.check"],
      }),
    ).toBeNull();
  });
});

describe("a Telegram bot that stopped polling", () => {
  const minutesAgo = (minutes: number) =>
    new Date(Date.now() - minutes * 60_000).toISOString();
  const bot: ChannelConnection = {
    id: "018f3a1b-0000-7000-8000-0000000000e9",
    provider: "telegram",
    channelId: "555000444",
    channelLabel: "quiet_bot",
    status: "connected",
    version: 1,
    createdAt: minutesAgo(600),
  };
  const botManager = meFixture({
    allow: { channel_connection: ["read", "create", "update", "delete"] },
  });

  it("shows when it last polled and saw an update, with no warning", async () => {
    stubApi({
      channels: [
        { ...bot, lastPolledAt: minutesAgo(1), lastUpdateAt: minutesAgo(30) },
      ],
      me: botManager,
    });
    render(<WorkspaceBotPanel provider="telegram" />);

    const row = await screen.findByTestId("telegram-connection");
    expect(within(row).getByText(/Last polled/)).toBeVisible();
    expect(within(row).getByText(/Last update/)).toBeVisible();
    expect(
      within(row).queryByText(englishCopy["connectors.telegramNotPolling"]),
    ).toBeNull();
  });

  it("warns that it has not polled since the last poll", async () => {
    stubApi({
      channels: [
        { ...bot, lastPolledAt: minutesAgo(45), pollingStopped: true },
      ],
      me: botManager,
    });
    render(<WorkspaceBotPanel provider="telegram" />);

    const row = await screen.findByTestId("telegram-connection");
    expect(
      within(row).getByText(englishCopy["connectors.telegramNotPolling"]),
    ).toBeVisible();
    expect(
      within(row).getByText(/has not polled this bot since/),
    ).toBeVisible();
  });

  it("says a bot that never polled has not polled yet", async () => {
    stubApi({ channels: [{ ...bot, pollingStopped: true }], me: botManager });
    render(<WorkspaceBotPanel provider="telegram" />);

    const row = await screen.findByTestId("telegram-connection");
    expect(
      within(row).getByText(englishCopy["connectors.telegramNeverPolled"]),
    ).toBeVisible();
  });

  it("leads the setup check with the same silence the row reports", async () => {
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
    render(<WorkspaceBotPanel provider="telegram" />);

    const row = await screen.findByTestId("telegram-connection");
    await userEvent.setup().click(
      await within(row).findByRole("button", {
        name: englishCopy["connectors.telegramSetup.check"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
    expect(
      await within(dialog).findByText(/has not polled this bot since/),
    ).toBeVisible();
  });

  it("offers no retry for a bot the endpoint would refuse", async () => {
    stubApi({
      channels: [{ ...bot, status: "error", lastPolledAt: minutesAgo(1) }],
      me: botManager,
    });
    render(<WorkspaceBotPanel provider="telegram" />);

    const row = await screen.findByTestId("telegram-connection");
    await within(row).findByRole("button", { name: "Disconnect" });
    expect(
      within(row).queryByRole("button", {
        name: englishCopy["connectors.business.retryEvents"],
      }),
    ).toBeNull();
  });

  it("retries the failed events of the bot and reports how many", async () => {
    const retry = { retried: 2, asked: [] as string[] };
    stubApi({
      channels: [{ ...bot, lastPolledAt: minutesAgo(1) }],
      me: botManager,
      retry,
    });
    render(<WorkspaceBotPanel provider="telegram" />);

    const row = await screen.findByTestId("telegram-connection");
    await userEvent.setup().click(
      within(row).getByRole("button", {
        name: englishCopy["connectors.business.retryEvents"],
      }),
    );
    expect(await screen.findByText(/Queued 2 retained events/)).toBeVisible();
    expect(retry.asked).toEqual([`/v1/channel-connections/${bot.id}/retry`]);
  });
});

describe("the Telegram bot's legal entity", () => {
  const entity = (
    id: string,
    name: string,
    isDefault: boolean,
  ): components["schemas"]["LegalEntity"] => ({
    id,
    is_default: isDefault,
    display_name: name,
    address: {},
    member_count: 0,
    version: 1,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  });
  const acme = entity("018f3a1b-0000-7000-8000-0000000000e1", "Acme", true);
  const wien = entity(
    "018f3a1b-0000-7000-8000-0000000000e2",
    "Acme Wien",
    false,
  );
  const bot: ChannelConnection = {
    id: "018f3a1b-0000-7000-8000-0000000000d1",
    provider: "telegram",
    channelId: "555000111",
    channelLabel: "acme_sales_bot",
    status: "connected",
    version: 1,
    legalEntityId: acme.id,
  };
  const admin = meFixture({
    allow: {
      channel_connection: ["read", "create", "update", "delete"],
      legal_entity: ["read"],
    },
  });

  it("is chosen on the bot's row once the company has two entities", async () => {
    const chosenEntities: unknown[] = [];
    stubApi({
      channels: [bot],
      me: admin,
      entities: [acme, wien],
      chosenEntities,
    });
    const user = userEvent.setup();
    render(<WorkspaceBotPanel provider="telegram" />);

    await user.click(
      await screen.findByRole("button", {
        name: "Change Legal entity of Telegram Acme",
      }),
    );
    await pickOption(
      user,
      await screen.findByRole("combobox", { name: "Legal entity of Telegram" }),
      "Acme Wien",
    );
    await user.click(screen.getByRole("button", { name: "Save" }));
    await vi.waitFor(() =>
      expect(chosenEntities).toEqual([
        {
          path: `/v1/channel-connections/${bot.id}/legal-entity`,
          legalEntityId: wien.id,
        },
      ]),
    );
  });

  it("is not shown while the company has one entity", async () => {
    stubApi({ channels: [bot], me: admin, entities: [acme] });
    render(
      <>
        <WorkspaceBotPanel provider="telegram" />
        <SessionSettled />
      </>,
    );
    await screen.findByTestId("telegram-connection");
    await screen.findByText("session settled");
    expect(screen.queryByText(/Legal entity of/)).toBeNull();
  });
});
