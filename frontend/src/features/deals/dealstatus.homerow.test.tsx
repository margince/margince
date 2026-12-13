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

type DealStatusCard = components["schemas"]["DealStatusCard"];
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
  expect(screen.getByText("Call Mira")).toBeInTheDocument();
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
