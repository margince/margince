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

// The bubble is Margince's voice, so the slot decides it and the writer does
// not. The violet count of sources still claims a model.
describe.each(["model", "deterministic"] as const)(
  "written by: %s",
  (writer) => {
    it("draws the deal's own call in the bubble", async () => {
      show(card({ generated_by: writer }));
      expect(await bubbleOf(CALL)).not.toBeNull();
    });

    it("draws the reason of the deal's move in the bubble", async () => {
      show(card({ generated_by: writer, next: move({ reason_by: writer }) }));
      expect(await bubbleOf(REASON)).not.toBeNull();
    });

    it("keeps a reason of no named writer in one piece", async () => {
      const reason = "The last exchange was 19 days ago. Book a meeting.";
      show(
        card({
          generated_by: writer,
          next: move({
            reason,
            recommendation: {
              deal_id: "demo-deal",
              rule: "meeting_request",
              policy_version: "1",
              basis_fingerprint: "b1",
              checked_at: "2030-01-15T06:00:00Z",
            },
          }),
        }),
      );
      expect(await bubbleOf(reason)).not.toBeNull();
    });

    it("draws Home's sentence in the bubble, with no count of sources", async () => {
      const made_by = writer === "model" ? "model" : "rule";
      show(card({ home_row: homeRow(made_by) }));
      expect(await bubbleOf(HOME)).not.toBeNull();
      expect(document.querySelector(".focus-card .badge-ai")).toBeNull();
    });
  },
);
