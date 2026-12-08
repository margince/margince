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
import type { components } from "../../api/schema";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy, type MessageKey } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import { TelegramChannelPanel } from "./connectors.telegramchannel";

type ChannelConnection = components["schemas"]["ChannelConnection"];
type BusinessConnection = components["schemas"]["TelegramBusinessConnection"];

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

const bot: ChannelConnection = {
  id: "018f3a1b-0000-7000-8000-0000000000d1",
  provider: "telegram",
  channelId: "555000111",
  channelLabel: "acme_sales_bot",
  status: "connected",
  version: 1,
  lastPolledAt: "2026-03-04T10:00:00Z",
  pollingStopped: false,
};

const team = { id: "018f3a1b-0000-7000-8000-0000000000e1", name: "Sales desk" };
const otherTeam = {
  id: "018f3a1b-0000-7000-8000-0000000000e2",
  name: "Support",
};

const pending: BusinessConnection = {
  id: "018f3a1b-0000-7000-8000-0000000000b1",
  accountId: "9001",
  ownerLabel: "Mira Keller",
  status: "pending_approval",
  captureEnabled: true,
  connectedAt: "2026-03-02T10:00:00Z",
};
const live: BusinessConnection = {
  ...pending,
  id: "018f3a1b-0000-7000-8000-0000000000b2",
  accountId: "9002",
  ownerLabel: "Jonas Weiss",
  status: "connected",
  approvedAt: "2026-03-03T10:00:00Z",
  seatId: "018f3a1b-0000-7000-8000-0000000000f1",
  readerTeamId: team.id,
  mailVisibility: "held",
};
const off: BusinessConnection = {
  ...pending,
  id: "018f3a1b-0000-7000-8000-0000000000b3",
  accountId: "9003",
  ownerLabel: "Lena Brandt",
  status: "disconnected",
};

const admin = meFixture({
  allow: { channel_connection: ["read", "create", "update", "delete"] },
});

// The refusal a write answers when the server will not take it.
const refusal = {
  status: 409,
  code: "conflict",
  title: "Conflict",
  detail: "The bot that carries this account is not running.",
};

type StubOpts = {
  retryCount?: number;
  /** Refuse every capture change with `refusal`. */
  captureRefused?: boolean;
  /** Refuse every retry with `refusal`. */
  retryRefused?: boolean;
  bots?: ChannelConnection[];
  accounts?: BusinessConnection[];
  me?: components["schemas"]["MeResponse"];
  approveStatus?: number;
  // A team whose seat already reads the account: the first approval naming
  // another team is refused with it.
  seatTeam?: string;
  visibilityStatus?: number;
  visibilityDetail?: string;
  /** Refuse the account list, as a failed refresh would. */
  listRefused?: boolean;
};

function stubApi(opts: StubOpts) {
  const calls: string[] = [];
  const bodies: Record<string, unknown> = {};
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const { pathname } = new URL(request.url);
      const key = `${request.method} ${pathname.replace(/^.*\/channel-connections/, "")}`;
      if (key === "GET ") {
        return jsonResponse({ data: opts.bots ?? [bot] });
      }
      if (pathname.endsWith("/me")) {
        return jsonResponse(opts.me ?? admin);
      }
      if (pathname.endsWith("/teams")) {
        return jsonResponse({ data: [team, otherTeam], page: {} });
      }
      if (
        request.method !== "GET" &&
        request.method !== "DELETE" &&
        request.body
      ) {
        bodies[key] = await request.clone().json();
      }
      calls.push(key);
      if (key === "GET /telegram-business") {
        if (opts.listRefused) return jsonResponse(refusal, 500);
        return jsonResponse({ data: opts.accounts ?? [] });
      }
      if (key.endsWith("/capture")) {
        if (opts.captureRefused) return jsonResponse(refusal, 409);
        const enabled = (await request.json()).enabled === true;
        opts.accounts = opts.accounts?.map((account) =>
          key === `PATCH /${account.id}/capture`
            ? { ...account, captureEnabled: enabled }
            : account,
        );
        return new Response(null, { status: 204 });
      }
      if (key.endsWith("/retry")) {
        if (opts.retryRefused) return jsonResponse(refusal, 409);
        return jsonResponse({ retried: opts.retryCount ?? 0 });
      }
      if (key.endsWith("/approve")) {
        const asked = bodies[key] as { readerTeamId?: string } | undefined;
        if (opts.seatTeam && asked?.readerTeamId !== opts.seatTeam) {
          return jsonResponse(
            {
              status: 409,
              code: "chat_account_readers_differ",
              title: "Conflict",
              details: { reader_team_id: opts.seatTeam },
            },
            409,
          );
        }
        if (opts.approveStatus === 409) {
          opts.listRefused = true;
          return jsonResponse(
            { status: 409, code: "conflict", title: "Conflict" },
            409,
          );
        }
        if (opts.approveStatus === 422) {
          return jsonResponse(
            {
              status: 422,
              code: "validation_error",
              title: "Unprocessable Entity",
              details: {
                errors: [
                  {
                    field: "reader_team_id",
                    code: "reader_team_required",
                    message: "a reader team is required",
                  },
                ],
              },
            },
            422,
          );
        }
        return jsonResponse({ ...pending, status: "connected" });
      }
      if (key.endsWith("/visibility")) {
        if (opts.visibilityStatus === 422) {
          return jsonResponse(
            {
              status: 422,
              code: "validation_error",
              title: "Unprocessable Entity",
              detail: opts.visibilityDetail,
              details: {
                errors: [
                  {
                    field: "posture",
                    code: "shared_posture_not_allowed",
                    message: "this workspace does not allow a shared mailbox",
                  },
                ],
              },
            },
            422,
          );
        }
        const asked = bodies[key] as { mail_visibility?: string } | undefined;
        return jsonResponse({
          ...live,
          mailVisibility: asked?.mail_visibility,
        });
      }
      if (key.startsWith("DELETE")) {
        return new Response(null, { status: 204 });
      }
      throw new Error(`unstubbed: ${key}`);
    }),
  );
  return Object.assign(calls, { bodies });
}

function render() {
  return rtlRender(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial="en">
        <ToastProvider>
          <TelegramChannelPanel />
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

async function openActions(
  user: ReturnType<typeof userEvent.setup>,
  owner: string,
) {
  await user.click(
    await screen.findByRole("button", { name: `Actions for ${owner}` }),
  );
}

function menuItem(key: MessageKey) {
  return screen.findByRole("button", { name: englishCopy[key] });
}

// The tone the toast that says `text` was raised with.
async function toastTone(text: string) {
  const said = await screen.findByText(text);
  return said.closest(".toast")?.querySelector(".dot")?.className;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("the Telegram Business accounts", () => {
  it("offers Set up under the bot while no account is linked", async () => {
    stubApi({});
    render();
    expect(
      await screen.findByRole("heading", {
        name: englishCopy["connectors.channel.businessGroup"],
      }),
    ).toBeVisible();
    expect(
      await screen.findByRole("button", { name: "Set up Telegram Business" }),
    ).toBeVisible();
    expect(screen.queryByTestId("telegram-business-connection")).toBeNull();
  });

  it("shows one row per status with its own badge and verbs", async () => {
    stubApi({ accounts: [pending, live, off] });
    const user = userEvent.setup();
    render();
    const rows = await screen.findAllByTestId("telegram-business-connection");
    expect(rows).toHaveLength(3);

    expect(within(rows[0]).getByText("Mira Keller")).toBeVisible();
    expect(
      within(rows[0]).getByText(englishCopy["connectors.tgbiz.statusPending"]),
    ).toBeVisible();
    expect(
      within(rows[0]).getByRole("button", { name: "Approve" }),
    ).toBeVisible();

    expect(
      within(rows[1]).getByText(englishCopy["connectors.business.awaiting"]),
    ).toBeVisible();
    expect(
      within(rows[1]).queryByRole("button", {
        name: englishCopy["connectors.tgbiz.approve"],
      }),
    ).toBeNull();
    await openActions(user, "Jonas Weiss");
    for (const key of [
      "connectors.tgbiz.changeReaders",
      "connectors.capture.pause",
      "connectors.business.retryEvents",
      "connectors.disconnect",
    ] as const) {
      expect(await menuItem(key)).toBeVisible();
    }

    expect(
      within(rows[2]).getByText(
        englishCopy["connectors.business.disconnected"],
      ),
    ).toBeVisible();
    expect(within(rows[2]).getByText(/switched this link off/)).toBeVisible();
    expect(
      within(rows[2]).queryByRole("button", {
        name: englishCopy["connectors.tgbiz.approve"],
      }),
    ).toBeNull();
  });

  it("offers a switched-off account only Disconnect", async () => {
    stubApi({ accounts: [off] });
    const user = userEvent.setup();
    render();
    await openActions(user, "Lena Brandt");
    expect(await menuItem("connectors.disconnect")).toBeVisible();
    for (const key of [
      "connectors.tgbiz.changeReaders",
      "connectors.capture.pause",
      "connectors.business.retryEvents",
    ] as const) {
      expect(
        screen.queryByRole("button", { name: englishCopy[key] }),
      ).toBeNull();
    }
  });

  async function openApprove(user: ReturnType<typeof userEvent.setup>) {
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["connectors.tgbiz.approve"],
      }),
    );
    return screen.findByRole("dialog");
  }

  it("pauses capture for only the selected approved account", async () => {
    const other = { ...live, id: "other-business", ownerLabel: "Other owner" };
    const calls = stubApi({ accounts: [pending, live, other, off] });
    const user = userEvent.setup();
    render();

    const rows = await screen.findAllByTestId("telegram-business-connection");
    const resume = { name: englishCopy["connectors.capture.resume"] };
    for (const row of rows) {
      expect(within(row).queryByRole("button", resume)).toBeNull();
    }

    await openActions(user, "Jonas Weiss");
    await user.click(await menuItem("connectors.capture.pause"));
    expect(
      await screen.findByText(englishCopy["connectors.capture.paused"]),
    ).toBeVisible();
    expect(calls.bodies[`PATCH /${live.id}/capture`]).toEqual({
      enabled: false,
    });
    expect(
      await within(rows[1]).findByText(
        englishCopy["connectors.business.captureOff"],
      ),
    ).toBeVisible();
    expect(within(rows[1]).getByText(new RegExp(team.name))).toBeVisible();
    expect(within(rows[2]).queryByRole("button", resume)).toBeNull();
    // Pause left the menu with the write; focus goes to the row's Resume.
    await waitFor(() =>
      expect(within(rows[1]).getByRole("button", resume)).toHaveFocus(),
    );
    expect(calls).not.toContain(`PATCH /${other.id}/capture`);
  });

  it("resumes a paused account and hands focus to its menu", async () => {
    const paused = { ...live, captureEnabled: false };
    const calls = stubApi({ accounts: [paused] });
    const user = userEvent.setup();
    render();

    const row = await screen.findByTestId("telegram-business-connection");
    await user.click(
      await within(row).findByRole("button", {
        name: englishCopy["connectors.capture.resume"],
      }),
    );
    expect(
      await screen.findByText(englishCopy["connectors.capture.resumed"]),
    ).toBeVisible();
    expect(calls.bodies[`PATCH /${live.id}/capture`]).toEqual({
      enabled: true,
    });
    await waitFor(() =>
      expect(
        within(row).queryByRole("button", {
          name: englishCopy["connectors.capture.resume"],
        }),
      ).toBeNull(),
    );
    // Resume left with the write; focus follows Pause into the row's menu.
    await waitFor(() =>
      expect(
        within(row).getByRole("button", {
          name: englishCopy["table.rowActions"].replace(
            "{name}",
            "Jonas Weiss",
          ),
        }),
      ).toHaveFocus(),
    );
  });

  it("shows a refused capture change as a danger toast and keeps the row", async () => {
    const calls = stubApi({ accounts: [live], captureRefused: true });
    const user = userEvent.setup();
    render();

    await openActions(user, "Jonas Weiss");
    await user.click(await menuItem("connectors.capture.pause"));
    expect(await toastTone(refusal.detail)).toContain("toast-dot-danger");
    expect(calls).toContain(`PATCH /${live.id}/capture`);
    expect(
      screen.queryByText(englishCopy["connectors.capture.paused"]),
    ).toBeNull();
    const row = screen.getByTestId("telegram-business-connection");
    expect(
      within(row).queryByText(englishCopy["connectors.business.captureOff"]),
    ).toBeNull();
  });

  it("needs a reader team, then posts the approval with it and reloads the list", async () => {
    const calls = stubApi({ accounts: [pending] });
    const user = userEvent.setup();
    render();
    const dialog = await openApprove(user);
    expect(within(dialog).getByText(/only the team you choose/)).toBeVisible();
    const confirm = within(dialog).getByRole("button", {
      name: englishCopy["connectors.tgbiz.approve"],
    });
    await user.click(confirm);
    await waitFor(() =>
      expect(within(dialog).getByRole("combobox")).toHaveAttribute(
        "aria-invalid",
        "true",
      ),
    );
    expect(calls.some((c) => c.endsWith("/approve"))).toBe(false);

    await user.click(within(dialog).getByRole("combobox"));
    await user.click(await screen.findByRole("option", { name: "Sales desk" }));
    await user.click(confirm);
    const key = `POST /telegram-business/${pending.id}/approve`;
    await waitFor(() => expect(calls).toContain(key));
    expect(calls.bodies[key]).toEqual({ readerTeamId: team.id });
    await waitFor(() =>
      expect(calls.filter((c) => c === "GET /telegram-business")).toHaveLength(
        2,
      ),
    );
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  async function approveWithTeam(user: ReturnType<typeof userEvent.setup>) {
    const dialog = await openApprove(user);
    await user.click(within(dialog).getByRole("combobox"));
    await user.click(await screen.findByRole("option", { name: "Sales desk" }));
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["connectors.tgbiz.approve"],
      }),
    );
    return dialog;
  }

  it("keeps an approval the server confirmed, and a newer pause, through a failed refresh", async () => {
    const opts: StubOpts = {
      accounts: [{ ...pending, captureEnabled: false }],
    };
    stubApi(opts);
    const user = userEvent.setup();
    render();
    const row = await screen.findByTestId("telegram-business-connection");
    opts.listRefused = true;
    await approveWithTeam(user);
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(await screen.findByRole("alert")).toBeVisible();
    // The Approve button that opened the dialog is gone with the approval.
    expect(
      screen.getByText(englishCopy["connectors.channel.businessGroup"]),
    ).toHaveFocus();
    expect(
      within(row).queryByRole("button", {
        name: englishCopy["connectors.tgbiz.approve"],
      }),
    ).toBeNull();
    // The answer says capture on, but the list read since recorded a pause.
    expect(
      within(row).getByRole("button", {
        name: englishCopy["connectors.capture.resume"],
      }),
    ).toBeVisible();
  });

  it("starts the approval with the team the account's seat already has", async () => {
    const calls = stubApi({
      accounts: [{ ...pending, readerTeamId: otherTeam.id }],
    });
    const user = userEvent.setup();
    render();
    const dialog = await openApprove(user);
    expect(within(dialog).getByRole("combobox")).toHaveTextContent("Support");
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["connectors.tgbiz.approve"],
      }),
    );
    const key = `POST /telegram-business/${pending.id}/approve`;
    await waitFor(() => expect(calls).toContain(key));
    expect(calls.bodies[key]).toEqual({ readerTeamId: otherTeam.id });
  });

  it("labels the team that read the account before, and says it keeps it", async () => {
    stubApi({ accounts: [{ ...pending, readerTeamId: otherTeam.id }] });
    const user = userEvent.setup();
    render();
    const dialog = await openApprove(user);
    const picker = within(dialog).getByRole("combobox");
    const earlier = (
      key: "connectors.tgbiz.earlierTeam" | "connectors.tgbiz.earlierTeamKept",
    ) => englishCopy[key].replaceAll("{team}", otherTeam.name);
    expect(picker).toHaveAccessibleDescription(
      earlier("connectors.tgbiz.earlierTeam"),
    );
    await user.click(picker);
    await user.click(await screen.findByRole("option", { name: team.name }));
    expect(picker).toHaveAccessibleDescription(
      earlier("connectors.tgbiz.earlierTeamKept"),
    );
  });

  it("gives a first approval no earlier team", async () => {
    stubApi({ accounts: [pending] });
    const user = userEvent.setup();
    render();
    const dialog = await openApprove(user);
    expect(
      within(dialog).getByRole("combobox"),
    ).not.toHaveAccessibleDescription();
  });

  it("says a first approval is held by the picked team, and follows the pick", async () => {
    stubApi({ accounts: [pending] });
    const user = userEvent.setup();
    render();
    const dialog = await openApprove(user);
    const picker = within(dialog).getByRole("combobox");
    const held = (name: string) =>
      `Held: only ${name} reads it. You can change who reads it later with Change who reads.`;
    await user.click(picker);
    await user.click(await screen.findByRole("option", { name: team.name }));
    expect(picker).toHaveAccessibleDescription(held(team.name));
    await user.click(picker);
    await user.click(
      await screen.findByRole("option", { name: otherTeam.name }),
    );
    expect(picker).toHaveAccessibleDescription(held(otherTeam.name));
  });

  it("names the team that already reads the account and picks it again", async () => {
    const calls = stubApi({ accounts: [pending], seatTeam: otherTeam.id });
    const user = userEvent.setup();
    render();
    const dialog = await approveWithTeam(user);
    expect(
      await within(dialog).findByText(
        /^Support already reads this account, so the team is set back to it/,
      ),
    ).toBeVisible();
    expect(within(dialog).getByRole("combobox")).toHaveTextContent("Support");
    expect(within(dialog).getByRole("combobox")).toHaveAccessibleDescription(
      expect.stringContaining(
        englishCopy["connectors.tgbiz.earlierTeam"].replaceAll(
          "{team}",
          otherTeam.name,
        ),
      ),
    );
    expect(calls.filter((c) => c === "GET /telegram-business")).toHaveLength(1);

    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["connectors.tgbiz.approve"],
      }),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(
      calls.bodies[`POST /telegram-business/${pending.id}/approve`],
    ).toEqual({ readerTeamId: otherTeam.id });
  });

  it("says the owner switched the link off on a 409, takes Approve away through a failed refresh, and closes onto the group title", async () => {
    stubApi({ accounts: [pending], approveStatus: 409 });
    const user = userEvent.setup();
    render();
    const dialog = await approveWithTeam(user);
    expect(
      await within(dialog).findByText(
        englishCopy["connectors.tgbiz.approveConflict"],
      ),
    ).toBeVisible();
    await waitFor(() =>
      expect(
        within(screen.getByTestId("telegram-business-connection")).queryByRole(
          "button",
          { name: englishCopy["connectors.tgbiz.approve"], hidden: true },
        ),
      ).toBeNull(),
    );
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    await waitFor(() =>
      expect(
        screen.getByText(englishCopy["connectors.channel.businessGroup"]),
      ).toHaveFocus(),
    );
  });

  it("asks for a team when approving answers 422 reader_team_required", async () => {
    stubApi({ accounts: [pending], approveStatus: 422 });
    const user = userEvent.setup();
    render();
    const dialog = await approveWithTeam(user);
    expect(
      await within(dialog).findByText(
        englishCopy["connectors.tgbiz.readerTeamRequired"],
      ),
    ).toBeVisible();
  });

  it("shows each account's reader team and visibility", async () => {
    stubApi({
      accounts: [
        live,
        { ...live, id: "x2", ownerLabel: "Ada", mailVisibility: "shared" },
        {
          ...live,
          id: "x3",
          ownerLabel: "Own",
          readerTeamId: null,
          mailVisibility: "classified",
        },
      ],
    });
    const user = userEvent.setup();
    render();
    const rows = await screen.findAllByTestId("telegram-business-connection");
    expect(
      await within(rows[0]).findByText(/Read by Sales desk · Held/),
    ).toBeVisible();
    expect(
      within(rows[1]).getByText(/Read by Sales desk · Shared/),
    ).toBeVisible();
    expect(within(rows[2]).getByText(/each chat is held/)).toBeVisible();
    await openActions(user, "Own");
    await menuItem("connectors.capture.pause");
    expect(
      screen.queryByRole("button", {
        name: englishCopy["connectors.tgbiz.changeReaders"],
      }),
    ).toBeNull();
  });

  async function openVisibility(user: ReturnType<typeof userEvent.setup>) {
    await openActions(user, "Jonas Weiss");
    await user.click(await menuItem("connectors.tgbiz.changeReaders"));
    const dialog = await screen.findByRole("dialog");
    await user.click(within(dialog).getByRole("radio", { name: /Shared/ }));
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["connectors.tgbiz.visibilityConfirm"],
      }),
    );
    return dialog;
  }

  it("sends the visibility change with confirm and reloads the list", async () => {
    const calls = stubApi({ accounts: [live] });
    const user = userEvent.setup();
    render();
    await openVisibility(user);
    const key = `PATCH /telegram-business/${live.id}/visibility`;
    await waitFor(() => expect(calls).toContain(key));
    expect(calls.bodies[key]).toEqual({
      mail_visibility: "shared",
      confirm: true,
    });
    await waitFor(() =>
      expect(calls.filter((c) => c === "GET /telegram-business")).toHaveLength(
        2,
      ),
    );
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("keeps a reader change the server confirmed, and only that, through a failed refresh", async () => {
    // The answer is the account as the server held it before another pause.
    const opts: StubOpts = { accounts: [{ ...live, captureEnabled: false }] };
    stubApi(opts);
    const user = userEvent.setup();
    render();
    const row = await screen.findByTestId("telegram-business-connection");
    await within(row).findByText(/Read by Sales desk · Held/);
    opts.listRefused = true;
    await openVisibility(user);
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(await screen.findByRole("alert")).toBeVisible();
    expect(within(row).getByText(/Read by Sales desk · Shared/)).toBeVisible();
    expect(
      within(row).getByRole("button", {
        name: englishCopy["connectors.capture.resume"],
      }),
    ).toBeVisible();
  });

  it("shows the refusal when the company has not opted in to shared", async () => {
    stubApi({
      accounts: [live],
      visibilityStatus: 422,
      visibilityDetail:
        "Shared mail visibility is not enabled for this company.",
    });
    const user = userEvent.setup();
    render();
    const dialog = await openVisibility(user);
    expect(
      await within(dialog).findByText(/not enabled for this company/),
    ).toBeVisible();
  });

  it("confirms before disconnecting and sends the delete", async () => {
    const calls = stubApi({ accounts: [live] });
    const user = userEvent.setup();
    render();
    await openActions(user, "Jonas Weiss");
    await user.click(await menuItem("connectors.disconnect"));
    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByText(/stops capturing from this account/),
    ).toBeVisible();
    expect(calls.some((c) => c.startsWith("DELETE"))).toBe(false);

    await user.click(
      within(dialog).getByRole("button", { name: "Disconnect" }),
    );
    await waitFor(() =>
      expect(calls).toContain(`DELETE /telegram-business/${live.id}`),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("offers no Disconnect to a reader without the delete grant", async () => {
    stubApi({
      accounts: [live],
      me: meFixture({ allow: { channel_connection: ["read", "update"] } }),
    });
    const user = userEvent.setup();
    render();
    await openActions(user, "Jonas Weiss");
    await menuItem("connectors.tgbiz.changeReaders");
    expect(
      screen.queryByRole("button", {
        name: englishCopy["connectors.disconnect"],
      }),
    ).toBeNull();
  });
});

// An account with retained failed work, the only kind Retry is offered for.
const failing: BusinessConnection = {
  ...live,
  lastErrorClass: "retained_events",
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
      within(row).getByText(englishCopy["connectors.tgbiz.botStopped"], {
        exact: false,
      }),
    ).toBeVisible();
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
