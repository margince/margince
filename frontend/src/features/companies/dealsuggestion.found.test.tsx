// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */

import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { DealSuggestion } from "../../components/dealsuggestions.queries";
import { translate } from "../../i18n";
import { en } from "../../i18n/en";
import { suggestion } from "../../testing/dealsuggestion.fixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { CompanySuggestions } from "./dealsuggestion.found";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function show(suggestions: readonly DealSuggestion[]) {
  const served = vi.fn(() =>
    jsonResponse({ data: suggestions, page: { has_more: false } }),
  );
  installFetchStub({
    "GET /me": meRoute({
      deal: ["read", "create", "update"],
      company: ["read"],
    }),
    "GET /deal-suggestions": served,
  });
  render(
    <StoryProviders>
      <CompanySuggestions companyId={suggestion.company_id} />
    </StoryProviders>,
  );
  return served;
}

describe("the deals found on a company's page", () => {
  it("draws each with its evidence, worded by kind", async () => {
    const title = "They asked for a second phase";
    show([
      {
        ...suggestion,
        name_hint: "opportunity_signalled",
        confidence: 0.5,
        amount_minor: null,
        currency: null,
        evidence: [
          {
            kind: "signal",
            signal_id: "sg-e",
            occurred_at: "2026-09-25T10:00:00Z",
            title,
          },
        ],
      },
    ]);

    const hint = en["dealSuggestion.hint.opportunity_signalled"];
    expect(await screen.findByText(`Acme GmbH: ${hint}`)).toBeTruthy();
    expect(
      screen.getByText(
        translate("en", "dealSuggestion.evidence.signal", { title }),
      ),
    ).toBeTruthy();
    expect(
      screen.getByText(
        translate("en", "provider.profile.confidence", { percent: "50" }),
      ),
    ).toBeTruthy();
  });

  it("draws nothing for a company with none", async () => {
    const served = show([]);
    await waitFor(() => expect(served).toHaveBeenCalled());
    expect(screen.queryByTestId("deal-suggestion")).toBeNull();
  });
});
