// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import type { Command } from "../lib/palettecommand";
import { writeRecents } from "../lib/paletterecents.storage";
import { removeStored, STORAGE_KEYS } from "../lib/storage";
import { meFixture, READS_RECORDS } from "../testing/mefixture";
import { recordNamesRoutes } from "../testing/recordnames.testkit";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../testing/story-utils";
import { CREATE_ID } from "./nav";
import { CommandPalette, useBuiltinCommands } from "./palette";

// The palette had no story at all. It was mounted CLOSED behind the top bar in
// the shell and top-bar stories — a live seam, so the button opens something —
// which documents the button and none of the surface behind it. Every state
// below is one a reader meets and none of them was reviewable.
const meta: Meta<typeof CommandPalette> = {
  title: "Shell/Command palette",
  component: CommandPalette,
};
export default meta;
type Story = StoryObj<typeof CommandPalette>;

// A representative command set rather than the real `useBuiltinCommands`, which
// would need the whole settings-visibility probe to say anything: these stories
// are about the PANEL, and the command list is its input.
const COMMANDS: Command[] = [
  {
    id: "screen:brief",
    label: "Home",
    type: "screen",
    route: { screen: "home" },
  },
  {
    id: "screen:deals",
    label: "Deals",
    keywords: ["pipeline"],
    type: "screen",
    route: { screen: "deals" },
  },
  {
    id: "screen:settings-data-model",
    label: "Data model",
    keywords: ["products", "price list", "custom-fields"],
    type: "setting",
    route: { screen: "settings", id: "records" },
  },
  {
    id: "screen:settings-deals",
    label: "Deals",
    keywords: ["deal stages"],
    type: "setting",
    route: { screen: "settings", id: "deals" },
  },
  {
    id: "action:new-deal",
    label: "New deal",
    type: "action",
    route: { screen: "deals", id: CREATE_ID },
  },
];

function palette(
  hits: (body: unknown, url: URL) => Response | Promise<Response>,
) {
  removeStored(STORAGE_KEYS.paletteRecents);
  installFetchStub({ "GET /search": hits, "GET /me": meRoute({}) });
  return (
    <StoryProviders>
      <CommandPalette open onClose={() => undefined} commands={COMMANDS} />
    </StoryProviders>
  );
}

const noHits = () =>
  jsonResponse({ data: [], page: { next_cursor: null, has_more: false } });

// The palette clears its box on open, so a story cannot pre-fill it — the live
// arm only runs for a query somebody typed, which is the state worth a picture.
// Two characters is the floor the search arm waits for.
const type =
  (query: string) =>
  async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    // state: the palette clears its box on open, so only typing reaches a query
    const box = within(canvasElement).getByRole("combobox");
    await userEvent.type(box, query);
    await waitFor(() => expect(box).toHaveValue(query));
  };

// Opened, nothing typed: the whole command list, which is what ⌘K shows first.
export const Default: Story = {
  render: () => palette(noHits),
};
export const DefaultDark: Story = { ...Default, globals: { theme: "dark" } };

// The list screen and the settings page share a name; the badge parts them.
export const SettingBesideScreen: Story = {
  render: () => palette(noHits),
  play: type("deals"),
};
export const SettingBesideScreenPhone: Story = {
  ...SettingBesideScreen,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// What C opens off a list screen: the product's create commands and nothing else.
function CreatePalette() {
  return (
    <CommandPalette
      open
      mode="create"
      onClose={() => undefined}
      commands={useBuiltinCommands()}
    />
  );
}

export const CreateOnly: Story = {
  render: () => {
    removeStored(STORAGE_KEYS.paletteRecents);
    installFetchStub({
      "GET /search": noHits,
      "GET /me": meRoute(READS_RECORDS),
    });
    return (
      <StoryProviders>
        <CreatePalette />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the create commands arrive after the session read
    const canvas = within(canvasElement.ownerDocument.body);
    await canvas.findByRole("option", { name: /New project/ });
  },
};

export const CreateOnlyDark: Story = {
  ...CreateOnly,
  globals: { theme: "dark" },
};

// Live record hits under the commands, grouped under the kind each one is, in
// the reader's language. The mail about the account sits below the account
// however much higher it ranked: relevance does not compare across kinds, and
// a short list ranked across them used to be all mail and no company. A
// contact found only through the account says so, under the record's mark.
const DEAL_HITS = [
  {
    type: "deal",
    id: "d1",
    title: "Fleet renewal 2027",
    standing: {
      state: "open",
      stage: "Negotiation",
      amount_minor: 42_000_000,
      currency: "EUR",
      due_on: "2026-12-12",
    },
  },
  {
    type: "deal",
    id: "d2",
    title: "Service contract 2026",
    standing: {
      state: "won",
      stage: "Closed won",
      amount_minor: 6_400_000,
      currency: "EUR",
    },
  },
  {
    type: "deal",
    id: "d3",
    title: "Scrubber pilot, Hall 4",
    standing: {
      state: "open",
      stage: "Proposal",
      masked_fields: ["amount_minor", "currency"],
    },
  },
];

export const WithRecordHits: Story = {
  render: () =>
    palette(() =>
      jsonResponse({
        data: [
          {
            type: "activity",
            id: "a1",
            title: "Re: Acme renewal terms",
            email_summary: {
              activity_id: "a1",
              subject: "Re: Acme renewal terms",
              occurred_at: "2026-09-01T09:15:00Z",
              counterparty: "Dana Buyer",
            },
          },
          {
            type: "contact",
            id: "p1",
            title: "Dana Buyer",
            standing: {
              job_title: "Chief financial officer",
              last_activity_at: "2026-09-01T09:15:00Z",
            },
          },
          {
            type: "contact",
            id: "p2",
            title: "Jonas Weiß",
            works_at: { company_id: "o1", company_name: "Acme GmbH" },
          },
          {
            type: "company",
            id: "o1",
            title: "Acme GmbH",
            logo_url:
              "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 64 64'%3E%3Crect x='8' y='8' width='48' height='48' rx='10' fill='%230e7490'/%3E%3C/svg%3E",
          },
          { type: "company", id: "o2", title: "Brandt GmbH", is_partner: true },
          ...DEAL_HITS,
          {
            type: "lead",
            id: "l1",
            title: "Acme Robotics",
            snippet: "Acme Robotics AG",
            standing: { state: "new" },
          },
          {
            type: "project",
            id: "j1",
            title: "Scrubber rollout",
            snippet: "ACME-12 · Acme GmbH",
            standing: { state: "delivering", due_on: "2027-01-30" },
          },
          {
            type: "product",
            id: "pr1",
            title: "Kärcher floor scrubber",
            snippet: "KAR-9910",
          },
          { type: "tag", id: "t1", title: "Key account" },
        ],
        page: { next_cursor: null, has_more: false },
        types_with_more: ["activity"],
      }),
    ),
  play: type("acme"),
};

export const WithRecordHitsDark: Story = {
  ...WithRecordHits,
  globals: { theme: "dark" },
};

// Narrowed to one type, the list asks for more of it and holds nothing else.
// The strip keeps every type's count from the whole answer.
export const NarrowedToDeals: Story = {
  render: () =>
    palette((_, url) =>
      jsonResponse({
        data: url.searchParams.has("types")
          ? DEAL_HITS
          : [{ type: "contact", id: "p1", title: "Dana Buyer" }, ...DEAL_HITS],
        page: { next_cursor: null, has_more: false },
        types_with_more: url.searchParams.has("types") ? [] : ["deal"],
      }),
    ),
  play: async (context) => {
    // state: the list narrows only after a press on a type's count
    await type("acme")(context);
    const canvas = within(context.canvasElement);
    await userEvent.click(await canvas.findByRole("button", { name: /Deals/ }));
    await canvas.findByText("Fleet renewal 2027");
  },
};

// The wait, which is held back 300ms before it draws: a placeholder that
// flashed on every keystroke would report work already done. The story holds
// the read open so the bar is what the screenshot catches.
export const Searching: Story = {
  render: () => palette(() => new Promise<Response>(() => {}) as never),
  play: WithRecordHits.play,
};

// A record search that failed. It says so and keeps the commands usable beside
// it — it used to answer with an empty array, which is the same shape as "no
// matches" and told the reader the workspace holds nothing.
export const SearchFailed: Story = {
  render: () => palette(() => new Response("nope", { status: 500 })),
  play: WithRecordHits.play,
};

// Nothing matched, and nothing went wrong. The one state that may claim there
// is none.
export const NoMatches: Story = {
  render: () => palette(noHits),
  play: type("zzzzz"),
};

export const IdentifierBestMatch: Story = {
  render: () =>
    palette(() =>
      jsonResponse({
        data: [
          { type: "company", id: "o1", title: "Example customer", score: 4.1 },
          {
            type: "lead",
            id: "l1",
            title: "Lena Becker",
            identifier_match: "prefix",
            score: 8,
          },
        ],
        page: { has_more: false, next_cursor: null },
      }),
    ),
  play: async ({ canvasElement }) => {
    // state: the palette clears its box on open, so only typing reaches a query
    await userEvent.type(
      within(canvasElement).getByRole("combobox"),
      "lena@exam",
    );
    await within(canvasElement).findByText("Best match");
  },
};
export const IdentifierBestMatchDark: Story = {
  ...IdentifierBestMatch,
  globals: { theme: "dark" },
};

const RECENT_ID = "00000000-0000-4000-8000-000000000002";
function recentPalette(
  read: RouteMap["GET /records/references"] = recordNamesRoutes({
    contact: { [RECENT_ID]: "Anna Weber" },
  })["GET /records/references"],
) {
  const id = RECENT_ID;
  writeRecents(meFixture().user.id, [
    { kind: "record", entity_type: "contact", id, label: "Anna Weber" },
    { kind: "query", text: "Acme renewal" },
    { kind: "query", text: "Follow up next week" },
  ]);
  installFetchStub({
    "GET /records/references": read,
    "GET /me": meRoute({ contact: ["read"] }),
    "GET /search": noHits,
  });
  return (
    <StoryProviders>
      <CommandPalette open onClose={() => undefined} commands={COMMANDS} />
    </StoryProviders>
  );
}
export const Recent: Story = {
  beforeEach: () => () => removeStored(STORAGE_KEYS.paletteRecents),
  render: () => recentPalette(),
  play: async ({ canvasElement }) => {
    // state: a recent record shows its name once the read of current names answers
    await within(canvasElement).findByText("Anna Weber");
  },
};
export const RecentDark: Story = { ...Recent, globals: { theme: "dark" } };

export const RecentLoading: Story = {
  ...Recent,
  render: () => recentPalette(() => new Promise<Response>(() => {})),
  play: async ({ canvasElement }) => {
    // state: a recent record has no name to show until the read of current names answers
    const canvas = within(canvasElement);
    await canvas.findByText("Acme renewal");
    await canvas.findByText("Loading…");
  },
};
export const RecentLoadingDark: Story = {
  ...RecentLoading,
  globals: { theme: "dark" },
};
