// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { DealFocusCard } from "./dealfocus";
import type { DealStandingHead } from "./dealhowitstands";
import { DEAL, drifting, stageHistory } from "./dealstanding.fixtures";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// A deal the records call stalled: without Home's row the card would head
// with the record-derived "Gone quiet".
const stalled = { ...drifting, deal: { ...DEAL, stalled: true } };

function show(head: DealStandingHead) {
  installFetchStub({
    "GET /me": meRoute({ deal: ["read"], activity: ["read"] }),
    "GET /field-history": stageHistory,
    "GET /loss-reasons": () => jsonResponse({ data: [] }),
  });
  render(
    <StoryProviders>
      <DealFocusCard head={head} move={{ about: [] }} inputs={stalled} />
    </StoryProviders>,
  );
}

const verdict = {
  word: "Act now",
  tone: "warning",
  sentence: "The sentence of the Home row.",
} as const;

it("keeps Home's word and sentence when the records would head the card with their own verdict", async () => {
  show({ verdict, sources: { by: "records" }, fromHome: true });
  expect(await screen.findByText("Act now")).toBeInTheDocument();
  expect(screen.getByText("The sentence of the Home row.")).toBeInTheDocument();
  expect(screen.queryByText("Gone quiet")).not.toBeInTheDocument();
});

it("lets the records' verdict head the card when there is no Home row", async () => {
  show({
    verdict: { word: "Drifting", tone: "warning" },
    standing: "drifting",
    sources: { by: "records" },
  });
  expect(await screen.findByText("Gone quiet")).toBeInTheDocument();
});
