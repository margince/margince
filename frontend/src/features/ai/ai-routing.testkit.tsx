// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The routing card's fixtures, shared by its suites: the grant, the stubbed
// server and the reader's moves. One copy, so no suite is tested against a
// routing document the others never saw.

import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  type RenderResult,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import type userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { expect, vi } from "vitest";
import { type Locale, LocaleProvider } from "../../i18n";
import { type GrantSpec, meFixture } from "../../testing/mefixture";

// Settings → AI → Model routing: which vendor this installation's text is sent
// to. The server is the RBAC authority; this screen mirrors it by disabling
// (never hiding) the save for a reader who may not change it, so an operator
// can still SEE the binding they are asking somebody else to change.

export function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json", ETag: '"routing-v1"' },
  });
}

// Naming the grant rather than a role keeps the fixture honest about what the
// screen actually asks for.
export const ROUTING_EDITOR: GrantSpec = {
  ai_routing: ["read", "update"],
  ai_budget: ["read"],
};
export const ROUTING_READER: GrantSpec = { ai_routing: ["read"] };

/** What PUT /ai/routing carries, as these tests read it back. */
export type CapturedRouting = {
  profile: string;
  tiers: Record<
    string,
    { provider: string; model: string; base_url?: string; routing?: unknown }
  >;
  embeddings: {
    provider: string;
    model: string;
    base_url?: string;
    dimensions?: number;
  };
  decisions?: { provider: string; model: string; base_url?: string };
  premium_decisions?: { provider: string; model: string; base_url?: string };
  task_decisions?: Record<string, "default" | "premium">;
};

// The price sheet, which is also the catalogue this card offers from: a model
// outside it serves calls and reports UNPRICED. The full wire row, prices
// included — the picker renders them, so a fixture without them is not the
// shape this screen receives.
export function sheetRow(
  provider: string,
  model_id: string,
  lane: "chat" | "embeddings" | "decisions",
  input_per_mtok: string,
  output_per_mtok: string,
) {
  return {
    provider,
    model_id,
    lane,
    input_per_mtok,
    output_per_mtok,
    cache_read_per_mtok: "0",
    cache_write_per_mtok: "0",
    effective_date: "2026-08-01",
  };
}

export const SHEET = [
  sheetRow("gemini", "gemini-3.5-flash", "chat", "1.50", "9.00"),
  sheetRow("gemini", "gemini-3.1-flash-lite", "chat", "0.25", "1.50"),
  sheetRow("gemini", "gemini-3.1-pro-preview", "chat", "2.00", "12.00"),
  sheetRow("gemini", "gemini-embedding-001", "embeddings", "0.15", "0"),
  sheetRow("anthropic", "claude-opus-4-8", "chat", "5.00", "25.00"),
  // A decision model bills input alone, so the sheet leaves output blank.
  sheetRow("jev_compatible", "jev-classify", "decisions", "0.40", ""),
];

// Which vendors hold a credential. `anthropic` is bound by nothing in BOUND,
// so its absence never lights a row: the pill follows the ROUTING, and a vendor
// nobody points at is not this installation's problem.
export const PROVIDER_KEYS = [
  {
    provider: "gemini",
    configured: true,
    env_var: "GEMINI_API_KEY",
    usable: true,
    sent_by: ["gemini_decision"],
  },
  {
    provider: "anthropic",
    configured: false,
    env_var: "ANTHROPIC_API_KEY",
    usable: false,
  },
  {
    provider: "openai",
    configured: false,
    env_var: "OPENAI_API_KEY",
    usable: false,
  },
  {
    provider: "openai_compatible",
    configured: true,
    env_var: "OPENAI_COMPATIBLE_API_KEY",
    usable: true,
  },
  {
    provider: "jev",
    configured: true,
    env_var: "TYPESAFE_API_KEY",
    usable: true,
  },
  {
    provider: "jev_compatible",
    configured: false,
    env_var: "JEV_COMPATIBLE_API_KEY",
    usable: true,
    optional: true,
  },
];

export const BOUND = {
  profile: "eu_hosted",
  tiers: {
    premium: { provider: "gemini", model: "gemini-3.5-flash" },
    cheap_cloud: { provider: "gemini", model: "gemini-3.1-flash-lite" },
  },
  embeddings: { provider: "gemini", model: "gemini-embedding-001" },
};

// What an installation that has bound nothing answers: an empty tier map, not
// null — the contract is explicit that it says so with `{}`.
export const UNBOUND = {
  profile: "",
  tiers: {},
  embeddings: { provider: "", model: "" },
};

export const VENDOR_MODELS: Record<string, unknown> = {
  gemini: {
    provider: "gemini",
    models: [
      // Newer than anything on the sheet: the model a reader came looking for.
      {
        id: "gemini-4.0-flash",
        display_name: "Gemini 4.0 Flash",
        lane: "chat",
      },
      {
        id: "gemini-3.5-flash",
        display_name: "Gemini 3.5 Flash",
        lane: "chat",
      },
      { id: "gemini-embedding-001", lane: "embeddings" },
    ],
  },
  // Google documents one decision model, and the server offers it alone.
  gemini_decision: {
    provider: "gemini_decision",
    models: [{ id: "gemini-decision-1", lane: "decisions" }],
  },
  anthropic: { provider: "anthropic", models: [], unavailable: "no_key" },
  // ollama is left to the stub's default answer (reachable, nothing pulled);
  // vllm is the keyless adapter nothing is listening for.
  vllm: { provider: "vllm", models: [], unavailable: "unreachable" },
};

export function backendFor(
  allow: GrantSpec,
  routing: unknown = BOUND,
  {
    sheetStatus = 200,
    providerKeys = PROVIDER_KEYS,
  }: {
    sheetStatus?: number;
    providerKeys?: readonly {
      provider: string;
      configured: boolean;
      env_var: string;
      usable: boolean;
      optional?: boolean;
      sent_by?: readonly string[];
    }[];
  } = {},
) {
  let stored = routing;
  let revision = 1;
  // Set by `raceNextPut`: a colleague's write that lands after the editor's
  // own re-read and just before its PUT, so the server's If-Match catches it.
  let racing: unknown;
  // Typed as the document this endpoint takes, so an assertion can read a field
  // off it without an unchecked cast at every call site. The stub still stores
  // whatever arrives — the type is a claim about the ENDPOINT, not a check on
  // the body, and a test asserting the wrong shape fails on the assertion.
  let capturedPut: CapturedRouting | null = null;
  let putCount = 0;
  const etag = () => `"routing-v${revision}"`;
  const fetchMock = vi.fn(
    // biome-ignore lint/complexity/noExcessiveCognitiveComplexity: one stubbed server answering every endpoint the card calls, route by route; test files carry no complexity cap
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const req =
        input instanceof Request ? input : new Request(String(input), init);
      if (req.url.endsWith("/v1/me")) {
        return jsonResponse(meFixture({ allow }));
      }
      if (req.url.includes("/ai/available-models/")) {
        // The lane rides along as a query parameter, so the provider is the
        // path segment before it — the vendor is what this stub answers for.
        const provider =
          req.url.split("/ai/available-models/")[1]?.split("?")[0] ?? "";
        return jsonResponse(
          VENDOR_MODELS[provider] ?? { provider, models: [] },
        );
      }
      if (req.url.includes("/ai/provider-keys")) {
        return jsonResponse({
          providers: providerKeys.map((k) => ({ optional: false, ...k })),
        });
      }
      if (req.url.includes("/ai-model-rates")) {
        return sheetStatus === 200
          ? jsonResponse({ data: SHEET })
          : jsonResponse({ title: "forbidden" }, sheetStatus);
      }
      if (req.url.includes("/ai/routing")) {
        if (req.method === "PUT") {
          // The real server's rule: a stale If-Match is a 409, and the stub
          // holds it so the editor's conflict path is exercised end to end.
          if (racing !== undefined) {
            stored = racing;
            racing = undefined;
            revision++;
          }
          if (req.headers.get("If-Match") !== etag()) {
            return jsonResponse(
              { title: "Conflict", status: 409, code: "version_skew" },
              409,
            );
          }
          putCount++;
          capturedPut = (await req.json()) as CapturedRouting;
          stored = capturedPut;
          revision++;
        }
        const response = jsonResponse(stored);
        response.headers.set("ETag", etag());
        return response;
      }
      throw new Error(`unexpected request: ${req.method} ${req.url}`);
    },
  );
  return {
    fetchMock,
    /** Another admin saves `next`, moving the document on. */
    externalChange: (next: unknown = CHANGED_ELSEWHERE) => {
      stored = next;
      revision++;
    },
    /** A colleague saves `next` between the editor's re-read and its PUT. */
    raceNextPut: (next: unknown = CHANGED_ELSEWHERE) => {
      racing = next;
    },
    getCapturedPut: (): CapturedRouting | null => capturedPut,
    getPutCount: () => putCount,
  };
}

// A colleague's save that re-points `premium`, a lane the tests also edit.
export const CHANGED_ELSEWHERE = {
  ...BOUND,
  tiers: {
    ...BOUND.tiers,
    premium: { provider: "gemini", model: "gemini-3.1-pro-preview" },
  },
};

/** Opens one lane's editor, the way a reader does, and hands back the dialog. */
export async function openEditor(
  user: ReturnType<typeof userEvent.setup>,
  testId: string,
  verb: RegExp = /^edit\b/i,
) {
  const lane = await screen.findByTestId(testId);
  await user.click(within(lane).getByRole("button", { name: verb }));
  return screen.findByRole("dialog");
}

/** Saves the open editor and waits for the PUT it sends. */
export async function saveEditor(
  user: ReturnType<typeof userEvent.setup>,
  backend: ReturnType<typeof backendFor>,
) {
  const before = backend.getPutCount();
  const dialog = screen.getByRole("dialog");
  await user.click(
    within(dialog).getByRole("button", { name: /save binding/i }),
  );
  await waitFor(() => expect(backend.getPutCount()).toBe(before + 1));
  return backend.getCapturedPut();
}

export const render = (
  ui: ReactNode,
  locale: Locale = "en",
): RenderResult & { client: QueryClient } => {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const result = rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial={locale}>{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
  return { ...result, client };
};
