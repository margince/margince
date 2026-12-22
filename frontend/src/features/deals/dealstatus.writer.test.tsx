// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DealStatusCardPanel } from "./dealstatus";

type Card = components["schemas"]["DealStatusReading"];
type Move = NonNullable<Card["next"]>;
type HomeRow = NonNullable<Card["home_row"]>;

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const CALL = "They wait for the revised plan.";
const REASON = "Send the revised plan to the buyer.";
const HOME = "The buyer's request is due today.";

const card = (over: Partial<Card>): Card => ({
  deal_id: "demo-deal",
  story: { sentences: [] },
  verdict: {
    standing: "drifting",
    because: { sentences: [{ text: CALL, evidence: [] }] },
  },
  generated_at: "2030-01-15T06:00:00Z",
  generated_by: "model",
  ...over,
});

const move = (over: Partial<Move>): Move => ({
  action: "draft_email",
  reason: REASON,
  arguments: {},
  evidence: [],
  ...over,
});

const homeRow = (made_by: "model" | "rule"): HomeRow => ({
  id: "demo-deal",
  name: "Demo deal",
  state: "act_now",
  rank: 0,
  reader_role: "deal_owner",
  sentence: { text: HOME, made_by, made_at: "2030-01-15T06:00:00Z" },
  source: { kind: "request", at: "2030-01-15T06:40:00Z" },
  more_requests: 0,
  more_requests_at_least: false,
  mail_coverage_partial: false,
  new_since_brief: false,
  counts_for_today: true,
});

function show(answer: Card) {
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

const bubbleOf = async (text: string) =>
  (await screen.findByText(text)).closest("[data-voice]");

describe("the deal's own call", () => {
  it("stands in the bubble where a model wrote the card", async () => {
    show(card({}));
    expect(await bubbleOf(CALL)).not.toBeNull();
  });

  it("is plain where the records wrote it", async () => {
    show(card({ generated_by: "deterministic" }));
    expect(await bubbleOf(CALL)).toBeNull();
  });
});

describe("the reason of the deal's move", () => {
  it.each([
    ["a model's reason on a model's card", "model", "model", true],
    ["a rule's reason on a model's card", "deterministic", "model", false],
    [
      "a stored reason with no writer, on a model's card",
      undefined,
      "model",
      true,
    ],
    [
      "a stored reason with no writer, on the records' card",
      undefined,
      "deterministic",
      false,
    ],
  ] as const)("%s", async (_case, reason_by, generated_by, voiced) => {
    show(card({ generated_by, next: move({ reason_by }) }));
    expect((await bubbleOf(REASON)) !== null).toBe(voiced);
  });
});

describe("Home's sentence on a card a model wrote", () => {
  it("is plain with no count of sources where a rule wrote it", async () => {
    show(card({ home_row: homeRow("rule") }));
    expect(await bubbleOf(HOME)).toBeNull();
    expect(document.querySelector(".focus-card .badge-ai")).toBeNull();
  });

  it("stands in the bubble where a model wrote it", async () => {
    show(card({ home_row: homeRow("model") }));
    expect(await bubbleOf(HOME)).not.toBeNull();
  });
});
