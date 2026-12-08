/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

// The Telegram Business suites' one fake server and the panel they mount. It
// answers the panel's reads, records each write, and fails what an option names.

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render as rtlRender, screen } from "@testing-library/react";
import type userEvent from "@testing-library/user-event";
import { vi } from "vitest";
import type { components } from "../../api/schema";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy, type MessageKey } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import { TelegramChannelPanel } from "./connectors.telegramchannel";

export type ChannelConnection = components["schemas"]["ChannelConnection"];
export type BusinessConnection =
  components["schemas"]["TelegramBusinessConnection"];

export function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

export const bot: ChannelConnection = {
  id: "018f3a1b-0000-7000-8000-0000000000d1",
  provider: "telegram",
  channelId: "555000111",
  channelLabel: "acme_sales_bot",
  status: "connected",
  version: 1,
  lastPolledAt: "2026-03-04T10:00:00Z",
  pollingStopped: false,
};

export const team = {
  id: "018f3a1b-0000-7000-8000-0000000000e1",
  name: "Sales desk",
};
export const otherTeam = {
  id: "018f3a1b-0000-7000-8000-0000000000e2",
  name: "Support",
};

export const pending: BusinessConnection = {
  id: "018f3a1b-0000-7000-8000-0000000000b1",
  accountId: "9001",
  ownerLabel: "Mira Keller",
  status: "pending_approval",
  captureEnabled: true,
  connectedAt: "2026-03-02T10:00:00Z",
};
export const live: BusinessConnection = {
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
export const off: BusinessConnection = {
  ...pending,
  id: "018f3a1b-0000-7000-8000-0000000000b3",
  accountId: "9003",
  ownerLabel: "Lena Brandt",
  status: "disconnected",
};

export const admin = meFixture({
  allow: { channel_connection: ["read", "create", "update", "delete"] },
});

// The refusal a write answers when the server will not take it.
export const refusal = {
  status: 409,
  code: "conflict",
  title: "Conflict",
  detail: "The bot that carries this account is not running.",
};

export type StubOpts = {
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

function approveAnswer(opts: StubOpts, asked: { readerTeamId?: string }) {
  if (opts.seatTeam && asked.readerTeamId !== opts.seatTeam) {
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

function visibilityAnswer(opts: StubOpts, asked: { mail_visibility?: string }) {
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
  return jsonResponse({ ...live, mailVisibility: asked.mail_visibility });
}

function captureAnswer(opts: StubOpts, key: string, enabled: boolean) {
  if (opts.captureRefused) return jsonResponse(refusal, 409);
  opts.accounts = opts.accounts?.map((account) =>
    key === `PATCH /${account.id}/capture`
      ? { ...account, captureEnabled: enabled }
      : account,
  );
  return new Response(null, { status: 204 });
}

// The reads every suite needs, which are neither recorded nor refused.
function fixedRead(opts: StubOpts, key: string, pathname: string) {
  if (key === "GET ") return jsonResponse({ data: opts.bots ?? [bot] });
  if (pathname.endsWith("/me")) return jsonResponse(opts.me ?? admin);
  if (pathname.endsWith("/teams")) {
    return jsonResponse({ data: [team, otherTeam], page: {} });
  }
  return null;
}

function accountWrite(
  opts: StubOpts,
  key: string,
  body: Record<string, unknown>,
) {
  if (key === "GET /telegram-business") {
    return opts.listRefused
      ? jsonResponse(refusal, 500)
      : jsonResponse({ data: opts.accounts ?? [] });
  }
  if (key.endsWith("/capture")) {
    return captureAnswer(opts, key, body.enabled === true);
  }
  if (key.endsWith("/retry")) {
    return opts.retryRefused
      ? jsonResponse(refusal, 409)
      : jsonResponse({ retried: opts.retryCount ?? 0 });
  }
  if (key.endsWith("/approve")) return approveAnswer(opts, body);
  if (key.endsWith("/visibility")) return visibilityAnswer(opts, body);
  if (key.startsWith("DELETE")) return new Response(null, { status: 204 });
  throw new Error(`unstubbed: ${key}`);
}

export function stubApi(opts: StubOpts) {
  const calls: string[] = [];
  const bodies: Record<string, unknown> = {};
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const { pathname } = new URL(request.url);
      const key = `${request.method} ${pathname.replace(/^.*\/channel-connections/, "")}`;
      const read = fixedRead(opts, key, pathname);
      if (read) return read;
      const sent =
        request.method !== "GET" && request.method !== "DELETE" && request.body;
      const body = sent
        ? ((await request.json()) as Record<string, unknown>)
        : {};
      if (sent) bodies[key] = body;
      calls.push(key);
      return accountWrite(opts, key, body);
    }),
  );
  return Object.assign(calls, { bodies });
}

export function render() {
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

export async function openActions(
  user: ReturnType<typeof userEvent.setup>,
  owner: string,
) {
  await user.click(
    await screen.findByRole("button", { name: `Actions for ${owner}` }),
  );
}

export function menuItem(key: MessageKey) {
  return screen.findByRole("button", { name: englishCopy[key] });
}

// The tone the toast that says `text` was raised with.
export async function toastTone(text: string) {
  const said = await screen.findByText(text);
  return said.closest(".toast")?.querySelector(".dot")?.className;
}
