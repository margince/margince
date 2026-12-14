/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import {
  type BusinessConnection,
  bot,
  live,
  menuItem,
  openActions,
  pending,
  refusal,
  render,
  type StubOpts,
  stubApi,
  team,
} from "./connectors.telegrambusiness.testkit";
import { TelegramChannelPanel } from "./connectors.telegramchannel";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// An account with retained failed work, the only kind Retry is offered for.
const failing: BusinessConnection = {
  ...live,
  lastErrorClass: "retained_events",
  failedEvents: true,
};

it.each([
  { count: 1, message: /^Queued 1 retained event for another attempt\./ },
  { count: 2, message: /^Queued 2 retained events for another attempt\./ },
])(
  "uses the right word for $count queued Telegram events",
  async ({ count, message }) => {
    const calls = stubApi({ accounts: [failing], retryCount: count });
    render();
    const user = userEvent.setup({ delay: null });
    await openActions(user, "Jonas Weiss");
    await user.click(await menuItem("connectors.business.retryEvents"));
    expect(await screen.findByText(message)).toBeVisible();
    expect(calls).toContain(`POST /${live.id}/retry`);
  },
);

it("shows a refused retry in the account's row", async () => {
  stubApi({ accounts: [failing], retryRefused: true });
  render();
  const user = userEvent.setup();
  await openActions(user, "Jonas Weiss");
  await user.click(await menuItem("connectors.business.retryEvents"));
  expect(await screen.findByText(refusal.detail)).toBeVisible();
  expect(screen.queryByText(/^Queued/)).toBeNull();
});

it("offers no retry for an account whose capture is off", async () => {
  stubApi({ accounts: [{ ...failing, captureEnabled: false }] });
  render();
  const user = userEvent.setup();
  const row = await screen.findByTestId("telegram-business-connection");
  expect(
    within(row).getByRole("button", {
      name: englishCopy["connectors.capture.resume"],
    }),
  ).toBeVisible();
  await openActions(user, "Jonas Weiss");
  await menuItem("connectors.tgbiz.changeReaders");
  for (const key of [
    "connectors.business.retryEvents",
    "connectors.capture.pause",
  ] as const) {
    expect(screen.queryByRole("button", { name: englishCopy[key] })).toBeNull();
  }
});

describe("why a Telegram Business account is held up", () => {
  it("pauses an approved account while its bot is stopped, and points at the bot", async () => {
    stubApi({ bots: [{ ...bot, status: "error" }], accounts: [live] });
    render();

    const row = await screen.findByTestId("telegram-business-connection");
    expect(
      within(row).getByText(englishCopy["connectors.tgbiz.statusPaused"]),
    ).toBeVisible();
    expect(
      within(row).getByText(englishCopy["connectors.tgbiz.botRival"], {
        exact: false,
      }),
    ).toBeVisible();
  });

  it("sends a refused bot token to the bot row, which has Replace token", async () => {
    stubApi({ bots: [bot], accounts: [{ ...live, lastErrorClass: "auth" }] });
    render();

    const row = await screen.findByTestId("telegram-business-connection");
    expect(
      within(row).getByText(englishCopy["connectors.tgbiz.botTokenRefused"], {
        exact: false,
      }),
    ).toBeVisible();
    expect(
      within(row).queryByText(
        englishCopy["connectors.business.replaceCredentials"],
        { exact: false },
      ),
    ).not.toBeInTheDocument();
  });

  it("says why an account approved before waits for approval again", async () => {
    stubApi({ accounts: [{ ...pending, readerTeamId: team.id }] });
    render();

    const row = await screen.findByTestId("telegram-business-connection");
    expect(
      within(row).getByText(englishCopy["connectors.tgbiz.approveAgain"], {
        exact: false,
      }),
    ).toBeVisible();
  });

  it("dates the change and counts what the wait cost", async () => {
    stubApi({
      accounts: [
        {
          ...pending,
          readerTeamId: team.id,
          linkChangedAt: "2026-03-04T09:30:00Z",
          heldForApproval: 2,
        },
      ],
    });
    render();

    const row = await screen.findByTestId("telegram-business-connection");
    expect(
      within(row).getByText("Since then, 2 new messages were not kept.", {
        exact: false,
      }),
    ).toBeVisible();
    expect(
      within(row).queryByText(englishCopy["connectors.tgbiz.approveAgain"], {
        exact: false,
      }),
    ).toBeNull();
  });

  it("keeps the first-approval text for an account never approved", async () => {
    stubApi({ accounts: [pending] });
    render();

    const row = await screen.findByTestId("telegram-business-connection");
    expect(
      within(row).getByText(englishCopy["connectors.tgbiz.approveBeforeTest"], {
        exact: false,
      }),
    ).toBeVisible();
  });
});

describe("an account under a bot that is not polling", () => {
  it.each([
    ["has never polled", { lastPolledAt: undefined, pollingStopped: true }],
    ["stopped polling", { pollingStopped: true }],
  ])(
    "says Bot stopped and points at the bot when the bot %s",
    async (_case, poll) => {
      stubApi({ bots: [{ ...bot, ...poll }], accounts: [live] });
      render();
      const row = await screen.findByTestId("telegram-business-connection");
      expect(within(row).getByText("Bot stopped")).toBeVisible();
      expect(
        within(row).getByText(englishCopy["connectors.tgbiz.botStopped"], {
          exact: false,
        }),
      ).toBeVisible();
    },
  );

  // The bot row says nothing until the server marks polling stopped, so the
  // account under it waits for that too.
  it("does not say Bot stopped while a new bot waits for its first poll", async () => {
    stubApi({
      bots: [{ ...bot, lastPolledAt: undefined, pollingStopped: false }],
      accounts: [live],
    });
    render();
    const row = await screen.findByTestId("telegram-business-connection");
    expect(within(row).getByText(new RegExp(team.name))).toBeVisible();
    expect(within(row).queryByText("Bot stopped")).toBeNull();
  });
});

describe("the rows of the Telegram Business group", () => {
  it("keeps the rows through a failed refresh", async () => {
    const opts: StubOpts = { accounts: [live] };
    stubApi(opts);
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    rtlRender(
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">
          <TelegramChannelPanel />
        </LocaleProvider>
      </QueryClientProvider>,
    );
    const row = await screen.findByTestId("telegram-business-connection");
    opts.listRefused = true;
    await act(() =>
      client.refetchQueries({ queryKey: ["telegram-business-connections"] }),
    );
    expect(await screen.findByRole("alert")).toBeVisible();
    expect(row).toBeInTheDocument();
    expect(within(row).getByText("Jonas Weiss")).toBeVisible();
  });

  it("heads each account at h5 under the h4 group, and says only who reads it", async () => {
    stubApi({ accounts: [live] });
    render();
    const row = await screen.findByTestId("telegram-business-connection");
    const facts = row.querySelector(".provider-row-facts");
    expect(facts?.textContent).toMatch(/^Read by Sales desk · /);
    expect(row.textContent).not.toMatch(/Linked|Approved/);
    const group = screen.getByRole("heading", {
      name: englishCopy["connectors.channel.businessGroup"],
    });
    expect(group.tagName).toBe("H4");
    const name = screen.getByRole("heading", { name: "Jonas Weiss" });
    expect(name.tagName).toBe("H5");
  });

  it("offers Retry for an account with failed work", async () => {
    stubApi({ accounts: [failing] });
    render();
    const user = userEvent.setup();
    await openActions(user, "Jonas Weiss");
    expect(await menuItem("connectors.business.retryEvents")).toBeVisible();
  });
});

describe("focus after disconnecting a Telegram Business account", () => {
  it("lands on the group's title once the account is gone", async () => {
    const opts: StubOpts = { accounts: [live] };
    stubApi(opts);
    const user = userEvent.setup();
    render();
    await openActions(user, "Jonas Weiss");
    await user.click(await menuItem("connectors.disconnect"));
    const dialog = await screen.findByRole("dialog");
    // The server forgets the account, so the reload takes its row and menu.
    opts.accounts = [];
    await user.click(
      within(dialog).getByRole("button", { name: "Disconnect" }),
    );
    await waitFor(() =>
      expect(
        screen.getByText(englishCopy["connectors.channel.businessGroup"]),
      ).toHaveFocus(),
    );
  });

  it("goes back to the account's menu on Cancel", async () => {
    stubApi({ accounts: [live] });
    const user = userEvent.setup();
    render();
    await openActions(user, "Jonas Weiss");
    await user.click(await menuItem("connectors.disconnect"));
    const dialog = await screen.findByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    await waitFor(() =>
      expect(
        screen.getByRole("button", { name: "Actions for Jonas Weiss" }),
      ).toHaveFocus(),
    );
  });
});
