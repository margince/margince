// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The business-account suites' one fake server: it answers the panel's reads,
// records each write, and refuses the cases an option names.

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import type { ReactNode } from "react";
import { vi } from "vitest";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { meFixture } from "../../testing/mefixture";
import { BusinessAccountsPanel } from "./connectors.business";
import type { BusinessProvider } from "./connectors.businessapi";

export const team = {
  id: "018f3a1b-0000-7000-8000-0000000000e1",
  name: "Sales desk",
};
const metaNumber = {
  id: "p1",
  displayPhoneNumber: "+49 30 1",
  verifiedName: "Demo GmbH",
};

type ServerOptions = {
  retryCount?: number;
  failure?: boolean;
  notConfigured?: boolean;
  /** Refuse the account list, as a failed refresh would. */
  listRefused?: boolean;
  accounts?: unknown[];
  teams?: (typeof team)[];
  setupRefused?: boolean;
  /** Holds each list read until it settles, so a test sees the state a
   *  write left before the refresh lands. */
  listGate?: Promise<void>;
  /** The code a replacement of credentials is refused with. */
  credentialsRefused?: string;
  locale?: "en" | "de";
  /** The team whose seat already reads the account a connect names. */
  seatTeam?: string;
  /** Rows the page passes into the card after the accounts. */
  children?: ReactNode;
  /** The reader's `channel_connection` grants; every verb when unset. */
  grants?: ("read" | "create" | "update" | "delete")[];
  /** The message read by its activity id: its links, or refused when unset. */
  message?: { links: { entity_type: "contact"; entity_id: string }[] };
  /** Every account's conversation handling; none when unset. */
  handling?: { automation?: unknown; reader_ids: string[] };
  /** The roster a handling's colleagues are named from; empty when unset. */
  members?: { id: string; display_name: string }[];
};

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function problem(status: number, code: string, extra: object = {}) {
  return json({ status, code, title: "Refused", ...extra }, status);
}

/** The message an account's row links, and the name of its record. */
function messageAnswer(path: string, options: ServerOptions) {
  if (path.includes("/activities/"))
    return options.message
      ? json({ id: path.split("/").at(-1), ...options.message })
      : problem(404, "not_found");
  if (path.endsWith("/records/references"))
    return json({
      data: (options.message?.links ?? []).map((link) => ({
        id: link.entity_id,
        name: "Linh Tran",
        archived: false,
      })),
    });
  return undefined;
}

/** An account's conversation handling, and the roster that names its colleagues. */
function handlingAnswer(path: string, options: ServerOptions) {
  if (path.endsWith("/users"))
    return json({
      data: (options.members ?? []).map((member) => ({
        ...member,
        status: "active",
        is_agent: false,
        can_own_records: true,
      })),
      page: { has_more: false },
    });
  if (path.endsWith("/conversation-handling"))
    return json(options.handling ?? { reader_ids: [] });
  return undefined;
}

/** What the server answers before a request reaches the account routes. */
function fixedAnswer(path: string, options: ServerOptions) {
  if (path.endsWith("/me"))
    return json(
      meFixture({
        allow: {
          channel_connection: options.grants ?? [
            "read",
            "create",
            "update",
            "delete",
          ],
          ...(options.message ? { contact: ["read"] } : {}),
        },
      }),
    );
  if (path.endsWith("/teams"))
    return json({ data: options.teams ?? [team], page: {} });
  if (path.endsWith("/verification"))
    return json({ connection: {}, verifyToken: "demo-verification-once" });
  if (path.endsWith("/phone-numbers"))
    return json({
      data: [metaNumber, { id: "p2", displayPhoneNumber: "+49 30 2" }],
    });
  if (path.endsWith("/setup") && path.includes("/zalo-oa/"))
    return zaloSetupAnswer(options);
  if (path.endsWith("/setup"))
    return options.setupRefused
      ? problem(422, "whatsapp_token_rejected", {
          detail: "Meta rejected the access token.",
        })
      : json({
          subscribedNow: false,
          number: metaNumber,
          platform: "cloud_api",
        });
  return undefined;
}

/** Zalo's check renews the pair, so the list read after it shows the renewal.
 *  A refused check parks the account, as the server's renewer does. */
function zaloSetupAnswer(options: ServerOptions) {
  const refused = options.setupRefused;
  options.accounts = options.accounts?.map((account) =>
    typeof account === "object" && account !== null
      ? refused
        ? {
            ...account,
            status: "reauth_required",
            tokenRenewalRefusal: "grant_refused",
          }
        : { ...account, lastRenewedAt: zaloRenewedAt }
      : account,
  );
  if (refused)
    return problem(422, "zalo_check_needs_credentials", {
      detail: "Zalo no longer renews this account's tokens.",
    });
  return json({
    oaId: "9990001",
    oaName: "Shop OA",
    tokenExpiresAt: "2026-11-02T10:00:00Z",
    renewed: true,
  });
}

/** When the fake's Zalo check renewed the pair. */
export const zaloRenewedAt = "2026-11-01T09:00:00Z";

function listAnswer(path: string, options: ServerOptions) {
  if (options.notConfigured)
    return problem(503, "channel_credentials_not_configured");
  if (options.listRefused) return problem(500, "internal");
  return json({
    data: options.accounts ?? [],
    webhookUrl: path.endsWith("/zalo-oa")
      ? "https://crm.example/v1/channel-events/zalo-oa"
      : undefined,
  });
}

function changeReaders(
  path: string,
  asked: { readerTeamId?: string; mail_visibility?: string },
  options: ServerOptions,
) {
  const at = (options.accounts ?? []).findIndex((account) =>
    path.includes(`/${idOf(account)}/`),
  );
  const account = options.accounts?.[at];
  if (
    options.accounts === undefined ||
    typeof account !== "object" ||
    account === null
  )
    return problem(404, "not_found");
  const changed = {
    ...account,
    mailVisibility: asked.mail_visibility,
    ...(asked.readerTeamId ? { readerTeamId: asked.readerTeamId } : {}),
  };
  options.accounts = options.accounts.with(at, changed);
  return json(changed);
}

function writeAnswer(
  provider: BusinessProvider,
  path: string,
  asked: { readerTeamId?: string; mail_visibility?: string },
  options: ServerOptions,
) {
  if (path.endsWith("/retry"))
    return json({ retried: options.retryCount ?? 0 });
  if (path.endsWith("/credentials") && options.credentialsRefused)
    return problem(422, options.credentialsRefused, {
      detail: "An English sentence from the server.",
    });
  if (options.failure) return problem(409, "conflict");
  if (path.endsWith("/visibility")) return changeReaders(path, asked, options);
  if (options.seatTeam && asked.readerTeamId !== options.seatTeam)
    return problem(409, "chat_account_readers_differ", {
      details: { reader_team_id: options.seatTeam },
    });
  return json(
    provider === "whatsapp"
      ? {
          connection: {
            id: "demo-number",
            webhookUrl: "https://crm.example/v1/channel-events/whatsapp",
          },
          verifyToken: "demo-verification-once",
          setup: {
            subscribedNow: true,
            number: metaNumber,
            platform: "cloud_api",
          },
        }
      : { id: "demo-oa" },
    201,
  );
}

function idOf(account: unknown): unknown {
  return typeof account === "object" && account !== null && "id" in account
    ? account.id
    : undefined;
}

/** Renders one provider's card on the fake server, and answers each write
 *  the card made: its JSON body, or the method and path of one without. */
export function mount(provider: BusinessProvider, options: ServerOptions = {}) {
  const writes: unknown[] = [];
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const path = new URL(request.url).pathname;
      const fixed =
        fixedAnswer(path, options) ??
        handlingAnswer(path, options) ??
        messageAnswer(path, options);
      if (fixed) return fixed;
      if (request.method === "GET") {
        await options.listGate;
        return listAnswer(path, options);
      }
      const body = request.body ? await request.json() : null;
      writes.push(body ?? { method: request.method, path });
      if (request.method === "DELETE") {
        options.accounts = options.accounts?.filter(
          (account) =>
            path !== `/v1/channel-connections/${provider}/${idOf(account)}`,
        );
        return new Response(null, { status: 204 });
      }
      return writeAnswer(provider, path, body ?? {}, options);
    }),
  );
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial={options.locale ?? "en"}>
        <ToastProvider>
          <BusinessAccountsPanel provider={provider}>
            {options.children}
          </BusinessAccountsPanel>
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return Object.assign(writes, { client });
}
