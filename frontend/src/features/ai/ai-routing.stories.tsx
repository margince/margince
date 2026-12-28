// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { en as englishCopy } from "../../i18n/en";
import { status } from "../../testing/ai-admin.testkit";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { AiRoutingCard } from "./ai-routing";
import { AdapterFields, EmbeddingWidthField } from "./ai-routing-fields";
import { TiersTable } from "./ai-routing-lane";

// The installation's tier→model binding: which vendor serves each cost rung,
// and the egress posture that constrains what a rung may be bound to.
//
// /me is not optional furniture here, it selects the shape. `ai_routing:read`
// decides whether the binding is this reader's to see at all, and `update`
// decides whether the form is theirs to change — so the three seats below are
// three different cards, not one card with a disabled attribute.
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
// Reaches the AI tab on another grant and holds no ai_routing at all.
const NO_GRANT: GrantSpec = { automation: ["read"] };

const BOUND = {
  profile: "eu_hosted",
  tiers: {
    local_small: { provider: "ollama", model: "gemma3" },
    cheap_cloud: { provider: "gemini", model: "gemini-3.1-flash-lite" },
    premium: { provider: "gemini", model: "gemini-3.5-flash" },
    frontier: { provider: "gemini", model: "gemini-3.1-pro-preview" },
  },
  embeddings: { provider: "gemini", model: "gemini-embedding-001" },
};

// Every bound rung answering, the state a working installation is in.
const HEALTH: components["schemas"]["AiHealth"] = {
  window_hours: 1,
  rungs: Object.keys(BOUND.tiers).map((tier) => ({
    tier,
    healthy: true,
    calls: 12,
    failures: 0,
    median_latency_ms: 840,
  })),
};

// What the price sheet can cost a call on, and what each VENDOR says it serves.
// The two are different questions and the card shows both: the sheet is a table
// somebody maintains, the vendor list is asked live, and a model on the second
// but not the first is bindable and reads as unpriced.
const SHEET = [
  rate("gemini", "gemini-3.1-flash-lite", "chat", "0.25", "1.50"),
  rate("gemini", "gemini-3.5-flash", "chat", "1.50", "9.00"),
  rate("gemini", "gemini-embedding-001", "embeddings", "0.15", "0"),
  rate("ollama", "gemma3", "chat", "0", "0"),
];

function rate(
  provider: string,
  model_id: string,
  lane: "chat" | "embeddings",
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
    effective_date: "2026-08-12",
  };
}

// Newer than anything the sheet carries — the case the live list exists for.
const VENDOR_LIST: Record<string, unknown> = {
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
      { id: "gemini-embedding-001", lane: "embeddings" },
    ],
  },
  ollama: { provider: "ollama", models: [{ id: "gemma3:latest" }] },
  gemini_vertex: {
    provider: "gemini_vertex",
    models: [
      { id: "gemini-3.5-flash", lane: "chat" },
      { id: "gemini-embedding-001", lane: "embeddings" },
    ],
  },
  anthropic: { provider: "anthropic", models: [], unavailable: "no_key" },
  vllm: { provider: "vllm", models: [], unavailable: "unreachable" },
};

const VERTEX_LOCATIONS = {
  provider: "gemini_vertex",
  locations: [
    {
      id: "eu",
      display_name: "EU (multi-region)",
      jurisdiction: "eu",
      resident: true,
    },
    {
      id: "europe-west4",
      display_name: "Netherlands",
      jurisdiction: "eu",
      resident: true,
    },
    {
      id: "europe-west2",
      display_name: "London",
      jurisdiction: "other",
      resident: false,
    },
    {
      id: "us",
      display_name: "US (multi-region)",
      jurisdiction: "us",
      resident: false,
    },
  ],
};

function story(
  routing: unknown,
  allow: GrantSpec = MANAGER,
  vendors: Record<string, unknown> = VENDOR_LIST,
  aiStatus: unknown = status,
  health: components["schemas"]["AiHealth"] = HEALTH,
  served: string[] = ["gemini", "ollama"],
) {
  return () => {
    installFetchStub({
      "GET /me": () => jsonResponse(meFixture({ allow })),
      "GET /ai/provider-health": () =>
        jsonResponse({ providers: [], configured: served }),
      "GET /ai/routing": () => {
        const response = jsonResponse(routing);
        response.headers.set("ETag", '"routing-v1"');
        return response;
      },
      // The tier lines read this. Unstubbed, the fallback answers with the
      // empty LIST envelope, which carries no `rows` for them to read.
      "GET /ai/call-stats": () =>
        jsonResponse({ window: "7d", group: "tier", rows: [] }),
      "GET /ai/status": () => jsonResponse(aiStatus),
      "GET /ai/health": () => jsonResponse(health),
      "GET /ai-model-rates": () => jsonResponse({ data: SHEET }),
      "GET /ai/provider-locations/gemini_vertex": () =>
        jsonResponse(VERTEX_LOCATIONS),
      "GET /ai/provider-keys": () =>
        jsonResponse({
          providers: [
            {
              provider: "gemini",
              configured: true,
              env_var: "GEMINI_API_KEY",
              usable: true,
              credential_kind: "api_key",
            },
            {
              provider: "anthropic",
              configured: false,
              env_var: "ANTHROPIC_API_KEY",
              usable: false,
              credential_kind: "api_key",
            },
            {
              provider: "gemini_vertex",
              configured: true,
              env_var: "GEMINI_VERTEX_SA_JSON",
              usable: true,
              credential_kind: "service_account",
            },
          ],
        }),
      ...Object.fromEntries(
        Object.entries(vendors).map(([provider, body]) => [
          `GET /ai/available-models/${provider}`,
          () => jsonResponse(body),
        ]),
      ),
    });
    return (
      <StoryProviders>
        <AiRoutingCard />
      </StoryProviders>
    );
  };
}

const meta = {
  title: "Settings/AI/AI models/Model tiers",
  component: AiRoutingCard,
  subcomponents: { AdapterFields, EmbeddingWidthField, TiersTable },
} satisfies Meta<typeof AiRoutingCard>;
export default meta;
type Story = StoryObj<typeof meta>;

// Every rung bound, mixing a local provider on the cheapest one — the shape a
// working installation is in, and the one where tier ORDER matters: the ladder
// reads cheapest to most capable, not alphabetically.
export const Bound: Story = { render: story(BOUND) };

// An installation that has bound nothing. Its AI lanes are absent, which is a
// state rather than a fault — nothing guesses which vendor an installation's
// text goes to — so this must not read as an error.
export const Unbound: Story = {
  render: story({
    profile: "eu_hosted",
    tiers: {},
    embeddings: { provider: "", model: "" },
  }),
};

// The same installation for a reader who may not bind a tier: why, and no offer.
export const UnboundReadOnly: Story = {
  render: story(
    {
      profile: "eu_hosted",
      tiers: {},
      embeddings: { provider: "", model: "" },
    },
    READER,
  ),
};

// The sovereign posture, which is the one that CONSTRAINS: it admits no cloud
// provider at all, so a reader has to be able to tell at a glance that the
// binding below it is limited by the choice above it.
export const SovereignProfile: Story = {
  render: story({
    ...BOUND,
    profile: "sovereign",
    tiers: { local_small: { provider: "ollama", model: "gemma3" } },
  }),
};

export const CloudProfile: Story = {
  render: story({ ...BOUND, profile: "cloud_frontier" }),
};

// A profile the server admits and this bundle has no name for yet.
export const UnnamedProfile: Story = {
  render: story({ ...BOUND, profile: "regional_partner" }),
};

// Read but not change. The binding stays fully legible — an operator who must
// ask somebody else to re-point a lane still needs to see where it points.
// The decision tiers left out offer no add, and one sentence says why.
export const ReadOnlySeat: Story = { render: story(BOUND, READER) };

// No read grant. The card keeps its place and says the binding is withheld,
// because an absent card would claim this installation binds no models — a
// statement about the data where the truth is only about who may see it. It
// asks the server for nothing, so there is no 403 error box either.
export const Withheld: Story = { render: story(BOUND, NO_GRANT) };

// A vendor that cannot be asked. The list falls back to the price sheet and the
// field's own hint says which state it is in — a vendor being unreachable must
// not empty the picker or fail the form, because the box still binds anything
// typed into it.
export const VendorCannotBeAsked: Story = {
  // Only GEMINI is overridden; the rest of the default list rides along, so the
  // lanes bound to other vendors still answer. Dropping them would have made
  // every other row read as a vendor that replied with nothing, which is a
  // different state from the one this story is about.
  render: story(BOUND, MANAGER, {
    ...VENDOR_LIST,
    gemini: { provider: "gemini", models: [], unavailable: "unreachable" },
  }),
};

// Dark. The profile and each tier's provider are carried by text on the panel
// surface; a token that flattens here costs the reader the one thing the card
// says.
export const BoundDark: Story = {
  globals: { theme: "dark" },
  render: story(BOUND),
};

export const BoundPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: story(BOUND),
  play: async ({ canvasElement }) => {
    // browser: layout, every verb of the tiers table sits inside its scroll box
    const canvas = within(canvasElement);
    await canvas.findAllByRole("button", { name: /^edit\b/i });
    const table = canvas.getByRole("table");
    const box = table.parentElement?.getBoundingClientRect();
    if (!box) throw new Error("the tiers table has no scroll box");
    let measured = 0;
    for (const verb of within(table).getAllByRole("button")) {
      const edge = verb.getBoundingClientRect();
      expect(edge.left).toBeGreaterThanOrEqual(box.left);
      expect(edge.right).toBeLessThanOrEqual(box.right);
      measured++;
    }
    expect(measured).toBeGreaterThan(0);
  },
};

export const UnkeyedAndFailing: Story = {
  render: story(
    {
      ...BOUND,
      tiers: {
        ...BOUND.tiers,
        frontier: { provider: "anthropic", model: "claude-opus-4-1" },
        local_large: { provider: "anthropic", model: "claude-opus-4-1" },
      },
    },
    MANAGER,
    VENDOR_LIST,
    status,
    {
      ...HEALTH,
      rungs: HEALTH.rungs.map((rung) =>
        rung.tier === "premium"
          ? {
              ...rung,
              healthy: false,
              failures: 7,
              last_sentinel: "provider_quota",
            }
          : rung,
      ),
    },
  ),
};

// The same unkeyed tiers on a process that fell back to the offline fake.
// They answer with test text, so the note says so instead of "cannot answer".
export const AnsweringFromTestProvider: Story = {
  render: story(
    {
      ...BOUND,
      tiers: {
        ...BOUND.tiers,
        frontier: { provider: "anthropic", model: "claude-opus-4-1" },
        local_large: { provider: "anthropic", model: "claude-opus-4-1" },
      },
    },
    MANAGER,
    VENDOR_LIST,
    status,
    HEALTH,
    ["fake"],
  ),
  play: async ({ canvasElement }) => {
    // state: the stand-in notice arrives with the provider health read
    await within(canvasElement).findByText(
      englishCopy["aiRouting.standIn.title"],
    );
  },
};

// One lane's editor, open: provider, model and the vendor's own list. It owns
// that one binding and saves it alone.
export const EditingATier: Story = {
  render: story(BOUND),
  play: async ({ canvasElement }) => {
    // state: the editor opens only on a lane's Edit, so no arg reaches it
    const canvas = within(canvasElement);
    const [edit] = await canvas.findAllByRole("button", { name: /^edit\b/i });
    if (!edit) throw new Error("no lane offers an edit");
    await userEvent.click(edit);
    await within(canvasElement.ownerDocument.body).findByRole("dialog");
  },
};

// Every lane on Gemini on Vertex at an EU location, under eu_hosted. Edit a
// lane: the Location list refuses London and the US.
export const VertexEuHosted: Story = {
  render: story({
    profile: "eu_hosted",
    tiers: {
      cheap_cloud: {
        provider: "gemini_vertex",
        model: "gemini-3.1-flash-lite",
        location: "eu",
      },
      premium: {
        provider: "gemini_vertex",
        model: "gemini-3.5-flash",
        location: "eu",
      },
    },
    embeddings: {
      provider: "gemini_vertex",
      model: "gemini-embedding-001",
      location: "europe-west4",
    },
  }),
};

// A decision model bound in front of the ladder. The row offers only the
// adapters that answer a decision, and says where the bound one processes text
// from the server's own reading.
const DECISION = {
  provider: "jev_compatible",
  model: "typesafe/jev-1.13",
  base_url: "https://openrouter.ai/api/alpha/decisions",
};
export const DecisionModel: Story = {
  render: story({ ...BOUND, decisions: DECISION }, MANAGER, VENDOR_LIST, {
    ...status,
    features: status.features.map((feature) => ({
      ...feature,
      decision_first: true,
      decision_candidate: {
        tier: "decide",
        provider: DECISION.provider,
        model: DECISION.model,
        processing: "cloud_provider",
      },
    })),
  }),
};

// Both decision tiers bound: the Default lane counts the tasks that ask it
// first, the Premium lane the rest.
export const DecisionTiers: Story = {
  render: story(
    {
      ...BOUND,
      decisions: DECISION,
      premium_decisions: {
        provider: "gemini_decision",
        model: "gemini-decision-1",
      },
      task_decisions: { [status.features[0]?.task ?? ""]: "premium" },
    },
    MANAGER,
    VENDOR_LIST,
    {
      ...status,
      features: status.features.map((feature, index) => ({
        ...feature,
        decides: true,
        decision_first: true,
        decision_tier: index === 0 ? "premium" : "default",
      })),
    },
  ),
};

// Only the Default model bound: the Premium tier is a row to add, saying what
// runs while it is absent.
export const PremiumToAdd: Story = {
  render: story({ ...BOUND, decisions: DECISION }, MANAGER, VENDOR_LIST),
};

export const DecisionTiersDark: Story = {
  ...DecisionTiers,
  globals: { theme: "dark" },
};
