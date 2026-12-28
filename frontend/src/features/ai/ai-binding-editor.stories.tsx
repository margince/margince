// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ComponentProps } from "react";
import { userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import type { RoutingRead } from "../../lib/ai-routing-query";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { BindingEditor } from "./ai-binding-editor";

type Routing = components["schemas"]["AiRouting"];

// `ai_routing:update` is what a manager holds and a reader lacks; the dialog's
// Recent calls read on `ai_diagnostics`, which both seats hold.
const MANAGER: GrantSpec = {
  ai_routing: ["read", "update"],
  ai_diagnostics: ["read"],
  ai_budget: ["read"],
};
const READER: GrantSpec = {
  ai_routing: ["read"],
  ai_diagnostics: ["read"],
  ai_budget: ["read"],
};

const LAST_WEEK = {
  window: "7d",
  group: "model",
  rows: [
    {
      key: "gemini-3.5-flash",
      calls: 43,
      failed: 0,
      timeouts: 0,
      p50_ms: 1300,
      p95_ms: 2600,
      tokens_in: 38700,
      tokens_out: 12900,
      cost_microusd: 10000,
      unpriced: 0,
    },
  ],
};

const ROUTING: Routing = {
  profile: "eu_hosted",
  tiers: {
    local_small: { provider: "ollama", model: "gemma3" },
    premium: { provider: "gemini", model: "gemini-3.5-flash" },
    frontier: { provider: "anthropic", model: "claude-opus-4-5" },
  },
  embeddings: { provider: "gemini", model: "gemini-embedding-001" },
};

const OPENED: RoutingRead = { routing: ROUTING, version: '"routing-v1"' };

// Anthropic takes a key and holds none; Ollama has no entry, so it takes none.
const KEYS = [
  {
    provider: "gemini",
    configured: true,
    env_var: "GEMINI_API_KEY",
    usable: true,
    optional: false,
    credential_kind: "api_key" as const,
  },
  {
    provider: "anthropic",
    configured: false,
    env_var: "ANTHROPIC_API_KEY",
    usable: false,
    optional: false,
    credential_kind: "api_key" as const,
  },
];

const SHEET = [
  {
    provider: "gemini",
    model_id: "gemini-3.5-flash",
    lane: "chat" as const,
    input_per_mtok: "1.50",
    output_per_mtok: "9.00",
    cache_read_per_mtok: "0",
    cache_write_per_mtok: "0",
    effective_date: "2026-08-12",
    source: "seed" as const,
  },
];

const VENDORS: Record<string, unknown> = {
  gemini: {
    provider: "gemini",
    models: [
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
    ],
  },
  anthropic: { provider: "anthropic", models: [], unavailable: "no_key" },
  ollama: { provider: "ollama", models: [{ id: "gemma3" }] },
};

const REFUSAL = {
  type: "https://errors.gradion.com/validation_error",
  title: "Validation failed",
  status: 422,
  code: "validation_error",
  detail: "Provider gemini cannot serve tier premium under this profile.",
};

function routingRead(): Response {
  const response = jsonResponse(ROUTING);
  response.headers.set("ETag", OPENED.version);
  return response;
}

function editor(
  put: RouteMap[string] = routingRead,
  allow: GrantSpec = MANAGER,
) {
  return (args: ComponentProps<typeof BindingEditor>) => {
    installFetchStub({
      "GET /me": () => jsonResponse(meFixture({ allow })),
      "GET /ai/call-stats": () => jsonResponse(LAST_WEEK),
      "GET /ai/routing": routingRead,
      "PUT /ai/routing": put,
      ...Object.fromEntries(
        Object.entries(VENDORS).map(([provider, body]) => [
          `GET /ai/available-models/${provider}`,
          () => jsonResponse(body),
        ]),
      ),
    });
    return (
      <StoryProviders>
        <BindingEditor {...args} />
      </StoryProviders>
    );
  };
}

async function pressSave(canvasElement: HTMLElement) {
  const body = within(canvasElement.ownerDocument.body);
  await userEvent.click(
    await body.findByRole("button", { name: en["aiRouting.saveBinding"] }),
  );
  return body;
}

const meta = {
  title: "Settings/AI/AI models/Binding editor",
  component: BindingEditor,
  args: {
    opened: OPENED,
    initial: {
      kind: "tier",
      tier: "premium",
      binding: { provider: "gemini", model: "gemini-3.5-flash" },
    },
    label: "premium",
    keys: KEYS,
    catalogue: SHEET,
    canManage: true,
    onClose: () => {},
  },
  render: editor(),
} satisfies Meta<typeof BindingEditor>;
export default meta;

type Story = StoryObj<typeof meta>;

export const EditingATier: Story = {};

export const KeyMissing: Story = {
  args: {
    initial: {
      kind: "tier",
      tier: "frontier",
      binding: { provider: "anthropic", model: "claude-opus-4-5" },
    },
    label: "frontier",
  },
};

export const ReadOnlySeat: Story = {
  args: { canManage: false },
  render: editor(routingRead, READER),
};

export const SaveRefused: Story = {
  render: editor(() => jsonResponse(REFUSAL, 422)),
  play: async ({ canvasElement }) => {
    // state: the refusal answers only a save, so no arg reaches it
    const body = await pressSave(canvasElement);
    await body.findByText(REFUSAL.detail);
  },
};

export const ChangedWhileEditing: Story = {
  render: editor(() =>
    jsonResponse({ title: "Conflict", status: 409, code: "version_skew" }, 409),
  ),
  play: async ({ canvasElement }) => {
    // state: the conflict answers only a save, so no arg reaches it
    const body = await pressSave(canvasElement);
    await body.findByText(en["aiAdmin.routingStale"]);
  },
};

export const EditingATierDark: Story = { globals: { theme: "dark" } };

const DECISIONS = {
  provider: "jev_compatible",
  model: "typesafe/jev-router",
  base_url: "https://openrouter.ai/api/alpha/decisions",
};

// The decision model bound, so the footer offers to remove it, with the
// OpenRouter preset beside its provider.
export const EditingTheDecisionModel: Story = {
  args: {
    opened: {
      routing: { ...ROUTING, decisions: DECISIONS },
      version: OPENED.version,
    },
    initial: { kind: "decisions", tier: "default", binding: DECISIONS },
    label: "decisions",
  },
};

export const EditingTheDecisionModelDark: Story = {
  ...EditingTheDecisionModel,
  globals: { theme: "dark" },
};
