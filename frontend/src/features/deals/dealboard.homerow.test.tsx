// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import type {
  BoardDeal,
  BoardMoneyColumn,
} from "../../design-system/pipelineboard";
import { UTC_ZONE } from "../../format/timezone";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DealPipelineBoard } from "./dealpipelineboard";

type HomeDealRow = components["schemas"]["HomeDealRow"];

// A card says what Home's row of the deal says, and warns of nothing itself.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const permitted = {
  permitted: true,
  verdict: "allowed",
  consent_recorded: true,
};

const homeRow = {
  id: "d1",
  name: "Fleet retrofit",
  state: "act_now",
  rank: 0,
  reader_role: "deal_owner",
  sentence: {
    text: "The buyer's request is due today.",
    made_by: "rule",
    made_at: "2030-01-15T06:00:00Z",
  },
  source: {
    kind: "request",
    party: { id: "c1", name: "Mira Keller" },
    at: "2030-01-15T06:40:00Z",
  },
  due: { at: "2030-01-15T09:00:00Z", has_time: true, owner: "buyer" },
  action: { kind: "call", label: { verb: "call", object: "Mira Keller" } },
  contact: {
    id: "c1",
    name: "Mira Keller",
    has_phone: true,
    has_email: true,
    call: permitted,
    email: permitted,
    missing: [],
  },
  more_requests: 0,
  more_requests_at_least: false,
  mail_coverage_partial: false,
  new_since_brief: false,
  counts_for_today: true,
} as HomeDealRow;

// A deal the server calls stalled: without Home's row the card warns of it.
const stalled: BoardDeal = {
  id: "d1",
  name: "Fleet retrofit",
  company: "",
  companyId: "",
  valueMinor: 4_800_000,
  currency: "EUR",
  idleSince: "2020-01-01T12:00:00Z",
  measuredAt: Date.parse("2030-01-15T12:00:00Z"),
  stalled: true,
};
const other: BoardDeal = { ...stalled, id: "d2", name: "Harbour crane" };

const column: BoardMoneyColumn = {
  stage: "s1",
  label: "Proposal",
  probabilityPct: 40,
  rawMinor: 4_800_000,
  weightedMinor: 1_920_000,
  currency: "EUR",
  deals: [stalled, other],
};

function show(homeRows?: ReadonlyMap<string, HomeDealRow>) {
  installFetchStub({ "GET /me": meRoute({ activity: ["read"] }) });
  render(
    <StoryProviders>
      <DealPipelineBoard
        columns={[column]}
        cardHref={(deal) => `#/deals/${deal.id}`}
        zone={UTC_ZONE}
        homeRows={homeRows}
      />
    </StoryProviders>,
  );
}

function card(dealId: string): HTMLElement {
  const found = document.querySelector<HTMLElement>(`[data-deal="${dealId}"]`);
  if (!found) throw new Error(`no card for deal ${dealId}`);
  return found;
}

it("draws the state, sentence, source, due time and action of Home's row", () => {
  show(new Map([["d1", homeRow]]));
  const mine = within(card("d1"));
  expect(mine.getByText("Act now")).toBeInTheDocument();
  expect(
    mine.getByText("The buyer's request is due today.").closest("[data-voice]"),
  ).toHaveAttribute("data-inline");
  expect(mine.getByText(/^Request from Mira Keller/)).toBeInTheDocument();
  expect(mine.getByText(/^Mira asked:/)).toBeInTheDocument();
  expect(mine.getByRole("link", { name: /^Call Mira/ })).toBeInTheDocument();
});

it("says that nothing is recorded in plain words, not in the bubble", () => {
  const nothing = {
    ...homeRow,
    state: "waiting",
    sentence: {
      ...homeRow.sentence,
      text: "No next step recorded.",
      states_absence: true,
    },
    source: { kind: "none" },
    due: undefined,
    action: undefined,
  } as HomeDealRow;
  show(new Map([["d1", nothing]]));
  const words = within(card("d1")).getByText("No next step recorded.");
  expect(words.closest("[data-voice]")).toBeNull();
});

it("sets a buyer's quote as plain text, not as words of Margince's", () => {
  const source = {
    ...homeRow.source,
    email_excerpt: "Please call before 11:00",
  };
  show(new Map([["d1", { ...homeRow, source }]]));
  const quote = within(card("d1")).getByText("“Please call before 11:00”");
  expect(quote.closest("[data-voice]")).toBeNull();
});

it("draws no stalled badge on a card whose row was read", () => {
  show(new Map([["d1", homeRow]]));
  expect(within(card("d1")).queryByText(/idle|stalled/i)).toBeNull();
});

it("keeps its own warning on a card whose row did not load", () => {
  show(new Map([["d1", homeRow]]));
  const bare = card("d2");
  expect(bare.querySelector(".deal-home")).toBeNull();
  expect(within(bare).getByText(/idle/i)).toBeInTheDocument();
});

it("draws no action for a colleague's deal, which has none", () => {
  const { action: _action, ...viewer } = homeRow;
  show(new Map([["d1", { ...viewer, reader_role: "viewer" } as HomeDealRow]]));
  const mine = within(card("d1"));
  expect(mine.getByText("The buyer's request is due today.")).toBeVisible();
  expect(mine.queryByRole("link", { name: /^Call/ })).toBeNull();
});

it("keeps the design system's warning while no rows are given", () => {
  show(undefined);
  expect(within(card("d1")).getByText(/idle/i)).toBeInTheDocument();
  expect(screen.queryByText("Act now")).toBeNull();
});
