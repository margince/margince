// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DealStatusCardPanel } from "./dealstatus";

type DealStatusCard = components["schemas"]["DealStatusReading"];
type HomeDealRow = components["schemas"]["HomeDealRow"];

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const permitted = {
  permitted: true,
  verdict: "allowed",
  consent_recorded: true,
};

// The row the server builds for Home and for this card with the same code.
const homeRow: HomeDealRow = {
  id: "demo-deal",
  name: "Demo deal",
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

function card(over: Partial<DealStatusCard>): DealStatusCard {
  return {
    deal_id: "demo-deal",
    story: { sentences: [{ text: "The story of the deal.", evidence: [] }] },
    verdict: {
      standing: "drifting",
      because: {
        sentences: [{ text: "The card's own generic headline.", evidence: [] }],
      },
    },
    generated_at: "2030-01-15T06:00:00Z",
    generated_by: "deterministic",
    ...over,
  } as DealStatusCard;
}

function show(answer: DealStatusCard) {
  installFetchStub({
    "GET /me": meRoute({ activity: ["read"] }),
    "GET /deals/demo-deal/status": () => jsonResponse(answer),
    "GET /deals/demo-deal/coverage": () =>
      jsonResponse({ stakeholders: [], risks: [] }),
  });
  render(
    <StoryProviders>
      <DealStatusCardPanel deal={{ id: "demo-deal", name: "Demo deal" }} />
    </StoryProviders>,
  );
}

it("heads the overview with the state, sentence, source, due time and action of the Home row", async () => {
  show(card({ home_row: homeRow }));
  expect(
    await screen.findByText("The buyer's request is due today."),
  ).toBeInTheDocument();
  expect(screen.getByText("Act now")).toBeInTheDocument();
  expect(screen.getByText(/^Request from Mira Keller/)).toBeInTheDocument();
  expect(screen.getByText(/^Mira asked:/)).toBeInTheDocument();
  expect(screen.getByRole("link", { name: /^Call Mira/ })).toBeInTheDocument();
  expect(
    screen.queryByText("The card's own generic headline."),
  ).not.toBeInTheDocument();
});

it("keeps the card's own headline when the server sent no Home row", async () => {
  show(card({}));
  expect(
    await screen.findByText("The card's own generic headline."),
  ).toBeInTheDocument();
  expect(screen.queryByText("Act now")).not.toBeInTheDocument();
});

const conflictingMove: DealStatusCard["next"] = {
  action: "draft_email",
  reason: "The card's own conflicting move.",
  arguments: {},
  evidence: [],
} as DealStatusCard["next"];

it("draws only the Home row's action when the card names a different move", async () => {
  show(card({ home_row: homeRow, next: conflictingMove }));
  expect(
    await screen.findByRole("link", { name: /^Call Mira/ }),
  ).toBeInTheDocument();
  expect(
    screen.queryByText("The card's own conflicting move."),
  ).not.toBeInTheDocument();
});

it("draws no move at all for a reader whose Home row has no action", async () => {
  const { action: _action, ...viewer } = homeRow;
  show(
    card({
      home_row: { ...viewer, reader_role: "viewer" } as HomeDealRow,
      next: conflictingMove,
    }),
  );
  expect(
    await screen.findByText("The buyer's request is due today."),
  ).toBeInTheDocument();
  expect(
    screen.queryByText("The card's own conflicting move."),
  ).not.toBeInTheDocument();
  expect(screen.queryByText("Call Mira")).not.toBeInTheDocument();
  expect(
    screen.queryByRole("link", { name: /^Call Mira/ }),
  ).not.toBeInTheDocument();
});
