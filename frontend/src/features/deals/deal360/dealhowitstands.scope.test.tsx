// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { translate, translatePlural } from "../../../i18n";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { deal, stages } from "../deals.testkit";
import { DealHowItStands } from "./dealhowitstands";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("keeps the model's date and source when the activity scope note is added", async () => {
  vi.stubGlobal("fetch", globalThis.fetch);
  installFetchStub({ "GET /me": meRoute({ deal: ["read"] }) });
  render(
    <StoryProviders>
      <DealHowItStands
        head={{
          verdict: {
            word: "On track",
            sentence: "The scope is agreed.",
            tone: "success",
          },
          standing: "live",
          sources: { by: "model", count: 1 },
          readAt: "2026-08-12T12:00:00Z",
        }}
        inputs={{
          deal: deal({
            last_activity_at: "2026-08-01T10:00:00Z",
            expected_close_date: null,
            stalled: false,
          }),
          stages,
          asOf: "2026-08-13T09:00:00Z",
          activities: [],
          offers: [],
          coverage: { withheld: true, pending: false },
          ladder: {
            advancing: false,
            advanceRefused: false,
            onAdvance: () => {},
          },
        }}
      />
    </StoryProviders>,
  );
  expect(
    await screen.findByText(translate("en", "deal.verdict.clockScope")),
  ).toBeTruthy();
  expect(
    screen.getByRole("heading", {
      name: translate("en", "standing.title", { date: "12 Aug" }),
    }),
  ).toBeTruthy();
  expect(
    screen.getByText(
      translatePlural("en", "standing.sources.model", 1, { count: "1" }),
    ),
  ).toBeTruthy();
});
