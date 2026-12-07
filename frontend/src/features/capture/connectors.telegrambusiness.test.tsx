/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import { TelegramBusinessPanel } from "./connectors.telegrambusiness";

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

type StubOpts = {
  retryCount?: number;
  bots?: ChannelConnection[];
  accounts?: BusinessConnection[];
  me?: components["schemas"]["MeResponse"];
  approveStatus?: number;
  // A team whose seat already reads the account: the first approval naming
  // another team is refused with it.
  seatTeam?: string;
  visibilityStatus?: number;
  visibilityDetail?: string;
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
        return jsonResponse({ data: opts.accounts ?? [] });
      }
      if (key.endsWith("/capture")) {
        const enabled = (await request.json()).enabled === true;
        opts.accounts = opts.accounts?.map((account) =>
          key === `PATCH /${account.id}/capture`
            ? { ...account, captureEnabled: enabled }
            : account,
        );
        return new Response(null, { status: 204 });
      }
      if (key.endsWith("/retry"))
        return jsonResponse({ retried: opts.retryCount ?? 0 });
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
        return jsonResponse(live);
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
        <TelegramBusinessPanel />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("the Telegram Business panel", () => {
  it("names the connected bot in the setup steps and shows the empty state", async () => {
    stubApi({});
    render();
    const steps = await screen.findByRole("list", {
      name: englishCopy["connectors.tgbiz.stepsTitle"],
    });
    expect(within(steps).getAllByRole("listitem")).toHaveLength(3);
    expect(within(steps).getByText("@acme_sales_bot")).toBeVisible();
    expect(
      await screen.findByText(englishCopy["connectors.tgbiz.emptyTitle"]),
    ).toBeVisible();
  });

  it("shows one row per status with its own badge and verbs", async () => {
    stubApi({ accounts: [pending, live, off] });
    render();
    const rows = await screen.findAllByTestId("telegram-business-connection");
    expect(rows).toHaveLength(3);

    expect(within(rows[0]).getByText("Mira Keller")).toBeVisible();
    expect(
      within(rows[0]).getByText(englishCopy["connectors.tgbiz.statusPending"]),
    ).toBeVisible();
    expect(
      within(rows[0]).getByRole("button", {
        name: englishCopy["connectors.tgbiz.approve"],
      }),
    ).toBeVisible();

    expect(
      within(rows[1]).getByText(englishCopy["connectors.business.awaiting"]),
    ).toBeVisible();
    expect(
      within(rows[1]).queryByRole("button", {
        name: englishCopy["connectors.tgbiz.approve"],
      }),
    ).toBeNull();
    expect(
      within(rows[1]).getByRole("button", {
        name: englishCopy["connectors.tgbiz.changeReaders"],
      }),
    ).toBeVisible();
    expect(
      within(rows[1]).getByRole("button", { name: "Actions for Jonas Weiss" }),
    ).toBeVisible();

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

  async function openApprove(user: ReturnType<typeof userEvent.setup>) {
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["connectors.tgbiz.approve"],
      }),
    );
    return screen.findByRole("dialog");
  }

  it("turns capture off and back on for only the selected approved account", async () => {
    const other = { ...live, id: "other-business", ownerLabel: "Other owner" };
    const calls = stubApi({ accounts: [pending, live, other, off] });
    const user = userEvent.setup();
    render();

    const rows = await screen.findAllByTestId("telegram-business-connection");
    const label = englishCopy["connectors.business.capture"];
    const capture = within(rows[1]).getByRole("switch", { name: label });
    const otherCapture = within(rows[2]).getByRole("switch", { name: label });
    expect(capture).toBeChecked();
    expect(within(rows[0]).queryByRole("switch")).toBeNull();
    expect(within(rows[3]).queryByRole("switch")).toBeNull();

    await user.click(capture);
    expect(
      await within(rows[1]).findByText(
        englishCopy["connectors.business.captureOff"],
      ),
    ).toBeVisible();
    expect(calls.bodies[`PATCH /${live.id}/capture`]).toEqual({
      enabled: false,
    });
    expect(capture).not.toBeChecked();
    expect(otherCapture).toBeChecked();
    expect(within(rows[1]).getByText(new RegExp(team.name))).toBeVisible();

    await user.click(capture);
    await waitFor(() => expect(capture).toBeChecked());
    expect(calls.bodies[`PATCH /${live.id}/capture`]).toEqual({
      enabled: true,
    });
    expect(otherCapture).toBeChecked();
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

  it("says the owner switched the link off when approving answers 409", async () => {
    const calls = stubApi({ accounts: [pending], approveStatus: 409 });
    const user = userEvent.setup();
    render();
    const dialog = await approveWithTeam(user);
    expect(
      await within(dialog).findByText(
        englishCopy["connectors.tgbiz.approveConflict"],
      ),
    ).toBeVisible();
    await waitFor(() =>
      expect(calls.filter((c) => c === "GET /telegram-business")).toHaveLength(
        2,
      ),
    );
  });

  it("asks for a team when approving answers 422 reader_team_required", async () => {
    stubApi({
      accounts: [pending],
      approveStatus: 422,
    });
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
    render();
    const rows = await screen.findAllByTestId("telegram-business-connection");
    expect(
      await within(rows[0]).findByText(/Read by Sales desk · Held/),
    ).toBeVisible();
    expect(
      within(rows[1]).getByText(/Read by Sales desk · Shared/),
    ).toBeVisible();
    expect(within(rows[2]).getByText(/each chat is held/)).toBeVisible();
    expect(
      within(rows[2]).queryByRole("button", {
        name: englishCopy["connectors.tgbiz.changeReaders"],
      }),
    ).toBeNull();
  });

  async function openVisibility(user: ReturnType<typeof userEvent.setup>) {
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["connectors.tgbiz.changeReaders"],
      }),
    );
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
    await user.click(
      await screen.findByRole("button", { name: "Actions for Jonas Weiss" }),
    );
    await user.click(await screen.findByRole("button", { name: "Disconnect" }));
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

  it("withdraws when no Telegram bot is connected", async () => {
    const calls = stubApi({ bots: [] });
    const { container } = render();
    await waitFor(() => expect(container).toBeEmptyDOMElement());
    expect(calls).not.toContain("GET /telegram-business");
  });

  it("withdraws from a reader who may delete but not update", async () => {
    const calls = stubApi({
      me: meFixture({
        roles: ["rep"],
        allow: { channel_connection: ["read", "delete"] },
      }),
    });
    const { container } = render();
    await waitFor(() => expect(container).toBeEmptyDOMElement());
    expect(calls).not.toContain("GET /telegram-business");
  });

  it("withdraws from a reader who holds neither verb", async () => {
    const calls = stubApi({
      me: meFixture({
        roles: ["rep"],
        allow: { channel_connection: ["read"] },
      }),
    });
    const { container } = render();
    await waitFor(() => expect(container).toBeEmptyDOMElement());
    expect(calls).not.toContain("GET /telegram-business");
  });
});

it.each([
  { count: 1, message: /^Queued 1 retained event for another attempt\./ },
  { count: 2, message: /^Queued 2 retained events for another attempt\./ },
])(
  "uses the right word for $count queued Telegram events",
  async ({ count, message }) => {
    stubApi({ accounts: [live], retryCount: count });
    render();
    const user = userEvent.setup({ delay: null });
    await user.click(
      await screen.findByRole("button", { name: "Actions for Jonas Weiss" }),
    );
    await user.click(
      screen.getByRole("button", {
        name: englishCopy["connectors.business.retryEvents"],
      }),
    );
    expect(await screen.findByText(message)).toBeVisible();
  },
);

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
