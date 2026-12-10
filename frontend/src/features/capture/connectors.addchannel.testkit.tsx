// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The add-channel suites' one fake server. Three suites walk the same dialog,
// and one server keeps them agreeing on what each provider answers. A case
// changes `server` and calls `poll`, which reads what the dialog's polling
// would read next, so no case waits on a clock.

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { vi } from "vitest";
import type { components } from "../../api/schema";
import { pickOption } from "../../design-system/select-testing";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { en, type MessageKey } from "../../i18n/en";
import { hashWithParams, NO_URL_PARAMS } from "../../lib/urlstate";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import { AddChannelDialog } from "./connectors.addchannel";
import { openedAt } from "./connectors.addchannel.address";
import type { CustomerChannel } from "./connectors.addchannel.model";

type ChannelConnection = components["schemas"]["ChannelConnection"];
type BusinessLink = components["schemas"]["TelegramBusinessConnection"];
type TraceEntry = components["schemas"]["CaptureTraceEntry"];
type BotSetup = components["schemas"]["TelegramBotSetup"];
type WhatsAppSetup = components["schemas"]["WhatsAppSetupResult"];
type ZaloDomainFile = components["schemas"]["ZaloDomainVerification"];

export const ADMIN: GrantSpec = {
  channel_connection: ["read", "create", "update", "delete"],
  capture_trace: ["read"],
};

export const team = {
  id: "018f3a1b-0000-7000-8000-0000000000e1",
  name: "Sales desk",
};

export const bot: ChannelConnection = {
  id: "018f3a1b-0000-7000-8000-0000000000d1",
  provider: "telegram",
  channelId: "555000111",
  channelLabel: "acme_sales_bot",
  status: "connected",
  version: 1,
  lastPolledAt: new Date().toISOString(),
};

export const healthySetup: BotSetup = {
  tokenAccepted: true,
  botUsername: "acme_sales_bot",
  businessMode: true,
  webhookRegistered: false,
  pendingUpdates: 0,
};

export const pendingLink: BusinessLink = {
  id: "018f3a1b-0000-7000-8000-0000000000b1",
  accountId: "9001",
  ownerLabel: "Mira Keller",
  status: "pending_approval",
  captureEnabled: true,
  connectedAt: "2026-03-02T10:00:00Z",
};

export const metaNumber = {
  id: "p1",
  displayPhoneNumber: "+49 30 1",
  verifiedName: "Demo GmbH",
};

export const WEBHOOK = "https://crm.example/v1/channel-events";

export function traceEntry(
  id: string,
  outcome: TraceEntry["outcome"],
): TraceEntry {
  return {
    id,
    connector: "telegram",
    outcome,
    outcome_now: outcome,
    occurred_at: "2026-03-04T09:30:00Z",
  };
}

type BusinessAccounts = Record<string, unknown>[] | "off" | number;

/** What the server holds. A number in place of an answer is the status it
 *  refuses with; "off" is an installation without that provider. */
export type FakeServer = {
  grants: GrantSpec;
  bots: ChannelConnection[] | "off";
  setup: BotSetup | number;
  links: BusinessLink[];
  teams: (typeof team)[];
  whatsapp: BusinessAccounts;
  zalo: BusinessAccounts;
  meta: { configured: boolean; config_id?: string };
  whatsappSetup: WhatsAppSetup | number;
  /** The name Zalo answers for the OA a connect checks; absent, it gave none. */
  zaloOAName?: string;
  /** The Zalo webhook URL the list answers; null when no public URL is set. */
  zaloWebhook: string | null;
  /** When an unsigned request last reached the Zalo webhook. */
  zaloReachedAt?: string;
  /** The mark store failed, so the list answers no moment and says so. */
  zaloUnread?: boolean;
  /** The Zalo verification file the api serves. */
  zaloDomain: ZaloDomainFile;
  activity: TraceEntry[];
  /** "METHOD /path" of every write, in order. */
  writes: string[];
  /** The path of every read, in order. */
  readPaths: string[];
};

export const ZALO_OA_NAME = "Demo Shop";

export function fakeServer(overrides: Partial<FakeServer> = {}): FakeServer {
  return {
    grants: ADMIN,
    bots: [],
    setup: healthySetup,
    links: [],
    teams: [team],
    whatsapp: [],
    zalo: [],
    meta: { configured: false },
    whatsappSetup: {
      subscribedNow: false,
      number: metaNumber,
      platform: "cloud_api",
    },
    zaloOAName: ZALO_OA_NAME,
    zaloWebhook: `${WEBHOOK}/zalo-oa`,
    zaloDomain: { locks: [] },
    activity: [],
    writes: [],
    readPaths: [],
    ...overrides,
  };
}

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function refused(status: number, code = "channel_provider_unreachable") {
  return json(
    { status, code, title: "Refused", detail: "Telegram did not answer." },
    status,
  );
}

const notConfigured = () => refused(503, "channel_connections_not_configured");

function answerOrRefusal(answer: object | number): Response {
  return typeof answer === "number" ? refused(answer) : json(answer);
}

const page = (data: unknown) =>
  json({ data, page: { next_cursor: null, has_more: false } });

function businessList(accounts: BusinessAccounts): Response {
  if (typeof accounts === "number") return refused(accounts);
  return accounts === "off" ? notConfigured() : page(accounts);
}

/** Zalo's list, with the webhook's mark as the fake store holds it. */
function zaloList(server: FakeServer, accounts: unknown[]): Response {
  return json({
    data: accounts,
    webhookUrl: server.zaloWebhook ?? undefined,
    webhookReachedAt: server.zaloUnread ? undefined : server.zaloReachedAt,
    webhookReachedUnread: server.zaloUnread || undefined,
  });
}

function reads(server: FakeServer, path: string): Response | undefined {
  if (path === "/me") return json(meFixture({ allow: server.grants }));
  if (path === "/channel-connections")
    return server.bots === "off" ? notConfigured() : page(server.bots);
  if (path.endsWith("/setup")) return answerOrRefusal(server.setup);
  if (path === "/channel-connections/telegram-business")
    return page(server.links);
  if (path === "/teams") return page(server.teams);
  if (path === "/channel-connections/whatsapp")
    return businessList(server.whatsapp);
  if (path === "/channel-connections/zalo-oa")
    return Array.isArray(server.zalo)
      ? zaloList(server, server.zalo)
      : businessList(server.zalo);
  if (path === "/channel-connections/zalo-oa/domain-verification")
    return json(server.zaloDomain);
  if (path.endsWith("/verification"))
    return json({ verifyToken: "demo-verification-again" });
  if (path === "/installation/oauth-apps/meta")
    return json({ provider: "meta", redirect_uris: [], ...server.meta });
  if (path === "/capture/activity/workspace") return page(server.activity);
  return undefined;
}

function writes(
  server: FakeServer,
  path: string,
  body: Readonly<{ oaId?: string }>,
): Response | undefined {
  if (path === "/channel-connections") {
    server.bots = [bot];
    return json(bot, 201);
  }
  if (path.endsWith("/approve")) {
    server.links = server.links.map((link) =>
      path.includes(link.id)
        ? { ...link, status: "connected", readerTeamId: team.id }
        : link,
    );
    return json(server.links.find((link) => path.includes(link.id)));
  }
  if (path.endsWith("/phone-numbers")) return json({ data: [metaNumber] });
  if (path.endsWith("/setup")) return answerOrRefusal(server.whatsappSetup);
  if (path === "/channel-connections/whatsapp") {
    const connection = { id: "wa-new", webhookUrl: `${WEBHOOK}/whatsapp` };
    server.whatsapp = [
      { ...connection, displayPhoneNumber: metaNumber.displayPhoneNumber },
    ];
    return json(
      {
        connection,
        verifyToken: "demo-verification-once",
        setup: {
          subscribedNow: true,
          number: metaNumber,
          platform: "cloud_api",
        },
      },
      201,
    );
  }
  if (path === "/channel-connections/zalo-oa") {
    server.zalo = [{ id: "oa-new", displayName: "Demo OA" }];
    return json(
      {
        id: "oa-new",
        oaId: body.oaId,
        oaName: server.zaloOAName,
        webhookUrl: `${WEBHOOK}/zalo-oa`,
      },
      201,
    );
  }
  return undefined;
}

/** Changes the one business account the flow connected. */
export function updateAccount(
  server: FakeServer,
  provider: "whatsapp" | "zalo",
  change: Record<string, unknown>,
) {
  const accounts = server[provider];
  if (!Array.isArray(accounts)) throw new Error(`${provider} lists nothing`);
  server[provider] = accounts.map((account) => ({ ...account, ...change }));
}

export function installServer(server: FakeServer) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const path = new URL(request.url).pathname.replace(/^\/v1/, "");
      if (request.method === "GET") {
        server.readPaths.push(path);
        return reads(server, path) ?? refused(404, "not_found");
      }
      server.writes.push(`${request.method} ${path}`);
      // Every write the flow makes is a POST, so another verb reaches no route.
      if (request.method !== "POST") return refused(405, "method_not_allowed");
      const body: Readonly<{ oaId?: string }> = request.headers
        .get("content-type")
        ?.includes("json")
        ? await request.json()
        : {};
      return writes(server, path, body) ?? refused(404, "not_found");
    }),
  );
}

/** What the test's one `userEvent` needs, such as `advanceTimers` under fake timers. */
type UserOptions = Parameters<typeof userEvent.setup>[0];

/** The settings page the channels live on, with no flow open. */
export const CHANNELS_PAGE = "#/settings/integrations/telegram";

export function mountWith(
  server: FakeServer,
  ui: ReactNode,
  userOptions?: UserOptions,
  address = CHANNELS_PAGE,
) {
  globalThis.location.hash = address;
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  installServer(server);
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ToastProvider>
          {ui}
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return {
    client,
    user: userEvent.setup(userOptions),
    /** Reads every open query again, as the next poll would. */
    poll: () => act(() => client.refetchQueries({ type: "active" })),
  };
}

/** The flow opened from the page's button, on `startWith` when given, as
 *  its address names it. */
export function mountDialog(
  server: FakeServer,
  startWith?: CustomerChannel,
  userOptions?: UserOptions,
) {
  const onClose = vi.fn();
  const onDone = vi.fn();
  const mounted = mountWith(
    server,
    <AddChannelDialog onClose={onClose} onDone={onDone} />,
    userOptions,
    hashWithParams(CHANNELS_PAGE, openedAt(NO_URL_PARAMS, "button", startWith)),
  );
  return { ...mounted, onClose, onDone };
}

export function button(key: MessageKey) {
  return screen.getByRole("button", { name: en[key] });
}

export function findButton(key: MessageKey) {
  return screen.findByRole("button", { name: en[key] });
}

/** The way on, refused until the step is met. */
export function nextButton() {
  return screen.getByRole("button", { name: /^(Next|Done)$/ });
}

/** The copy of `key` with its placeholders filled. */
export function copy(
  key: MessageKey,
  values: Record<string, string> = {},
): string {
  let text: string = en[key];
  for (const [name, value] of Object.entries(values)) {
    text = text.replace(`{${name}}`, value);
  }
  return text;
}

export const WHATSAPP_FIELDS: readonly MessageKey[] = [
  "connectors.business.wabaId",
  "connectors.business.accessToken",
  "connectors.business.appSecret",
];

// In the order the setup steps reach them: the app, the webhook, API Explorer.
export const ZALO_FIELDS: readonly MessageKey[] = [
  "connectors.business.appId",
  "connectors.business.appSecret",
  "connectors.business.oaSecretKey",
  "connectors.business.oaId",
  "connectors.business.accessToken",
  "connectors.business.refreshToken",
  "connectors.business.name",
];

/** Fills the provider's existing connect dialog and submits it. */
export async function connectInDialog(
  user: ReturnType<typeof userEvent.setup>,
  fields: readonly MessageKey[],
  confirm: MessageKey,
) {
  const dialog = within(
    await screen.findByRole("dialog", {
      name: en[
        fields === WHATSAPP_FIELDS
          ? "connectors.business.enterWhatsApp"
          : "connectors.business.enterZalo"
      ],
    }),
  );
  for (const [index, label] of fields.entries()) {
    await user.type(
      dialog.getByLabelText(en[label], { exact: false }),
      `demo-${index}`,
    );
  }
  if (fields === WHATSAPP_FIELDS) {
    await user.click(
      dialog.getByRole("button", {
        name: en["connectors.whatsapp.findNumbers"],
      }),
    );
    await user.click(await screen.findByRole("radio", { name: /\+49 30 1/ }));
  }
  await pickOption(
    user,
    dialog.getByRole("combobox", { name: en["sharedMailboxes.readerTeam"] }),
    team.name,
  );
  await user.click(dialog.getByRole("button", { name: en[confirm] }));
}
