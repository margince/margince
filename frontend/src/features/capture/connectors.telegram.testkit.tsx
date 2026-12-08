// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The Telegram connector suites' one fake server and the rows they mount. It
// answers the panel's reads, records each write, and fails what an option names.

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render as rtlRender, screen } from "@testing-library/react";
import type userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { vi } from "vitest";
import type { components } from "../../api/schema";
import { ProviderList } from "../../design-system/providerrow";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { meFixture } from "../../testing/mefixture";
import { WorkspaceBotRows } from "./connectors.telegram";

export type ChannelConnection = components["schemas"]["ChannelConnection"];
export type User = ReturnType<typeof userEvent.setup>;

export function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

export type StubOpts = {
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
  /** The bot POST /channel-connections creates, added to `channels`. */
  connects?: ChannelConnection;
  /** What PATCH /channel-connections/{id} confirms for a new token. */
  renews?: ChannelConnection;
  /** Fail every list read after a bot write, as a failed refresh does. */
  refreshFailsAfterWrite?: boolean;
  /** How many list reads failed. */
  failedReads?: number;
  /** What GET /legal-entities answers. */
  entities?: components["schemas"]["LegalEntity"][];
  /** The path and body of each PUT /channel-connections/{id}/legal-entity. */
  chosenEntities?: unknown[];
};

export function stubApi(opts: StubOpts) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const path = new URL(request.url).pathname;
      const answer =
        listAnswer(request, path, opts) ??
        readAnswer(request, path, opts) ??
        (await writeAnswer(request, path, opts));
      if (answer) return answer;
      throw new Error(`unstubbed: ${request.method} ${path}`);
    }),
  );
}

function listAnswer(request: Request, path: string, opts: StubOpts) {
  if (!path.endsWith("/channel-connections") || request.method !== "GET") {
    return undefined;
  }
  if (opts.channelsFail) {
    opts.failedReads = (opts.failedReads ?? 0) + 1;
    return jsonResponse({ code: "internal" }, 500);
  }
  if (opts.channelsNotConfigured) {
    return jsonResponse({ code: "channel_connections_not_configured" }, 503);
  }
  return jsonResponse({ data: opts.channels ?? [] });
}

function readAnswer(request: Request, path: string, opts: StubOpts) {
  // The Telegram card lists the Business accounts under its bot; none
  // are linked in these cases.
  if (path.endsWith("/telegram-business") || path.endsWith("/teams")) {
    return jsonResponse({ data: [], page: {} });
  }
  if (path.endsWith("/setup") && opts.setup) return jsonResponse(opts.setup);
  if (path.endsWith("/legal-entities") && opts.entities) {
    return jsonResponse({ data: opts.entities });
  }
  if (path.endsWith("/me") && request.method === "GET") {
    return jsonResponse(opts.me ?? meFixture({}));
  }
  return undefined;
}

async function writeAnswer(request: Request, path: string, opts: StubOpts) {
  const post = request.method === "POST";
  if (post && path.endsWith("/channel-connections") && opts.connects) {
    opts.channels = [...(opts.channels ?? []), opts.connects];
    opts.channelsFail = opts.refreshFailsAfterWrite;
    return jsonResponse(opts.connects, 201);
  }
  if (request.method === "PATCH" && opts.renews) {
    const renewed = opts.renews;
    opts.channels = opts.channels?.map((channel) =>
      channel.id === renewed.id ? renewed : channel,
    );
    opts.channelsFail = opts.refreshFailsAfterWrite;
    return jsonResponse(renewed);
  }
  const removed = opts.channels?.find(
    (channel) => path === `/v1/channel-connections/${channel.id}`,
  );
  if (request.method === "DELETE" && removed) {
    opts.channels = opts.channels?.filter((channel) => channel !== removed);
    return new Response(null, { status: 204 });
  }
  if (post && path.endsWith("/retry") && opts.retry) {
    opts.retry.asked.push(path);
    return jsonResponse({ retried: opts.retry.retried });
  }
  if (path.endsWith("/legal-entity") && request.method === "PUT") {
    const body = await request.json();
    opts.chosenEntities?.push({ path, ...body });
    opts.channels = opts.channels?.map((channel) =>
      path === `/v1/channel-connections/${channel.id}/legal-entity`
        ? { ...channel, legalEntityId: body.legalEntityId }
        : channel,
    );
    return jsonResponse(
      opts.channels?.find((channel) => path.includes(channel.id)),
    );
  }
  return undefined;
}

export function render(
  ui: ReactNode,
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } }),
) {
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ToastProvider>
          {ui}
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

// The Dispact bot's rows as the company service card holds them.
export function DispactRows({
  offerSetUp = false,
}: Readonly<{ offerSetUp?: boolean }>) {
  return (
    <ProviderList>
      <WorkspaceBotRows
        provider="dispact"
        setUpFacts={offerSetUp ? "connectors.bot.dispactEmptyNote" : undefined}
      />
    </ProviderList>
  );
}

export async function openActions(user: User, account: string) {
  await user.click(
    await screen.findByRole("button", { name: `Actions for @${account}` }),
  );
}

export function menuItem(name: string) {
  return screen.findByRole("button", { name });
}

export const botManager = meFixture({
  allow: { channel_connection: ["read", "create", "update", "delete"] },
});
