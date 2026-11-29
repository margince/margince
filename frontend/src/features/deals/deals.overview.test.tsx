/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import type { Locale } from "../../i18n";
import { StoryProviders } from "../../testing/story-utils";
import type { Offer } from "./deals";
import { OffersPanel } from "./deals.overview";

// Each row's badge names the offer's status in the reader's words; the wire's
// code never reaches the page.

afterEach(cleanup);

const draftOffer: Offer = {
  id: "o1",
  deal_id: "d1",
  offer_number: "OFF-0001",
  revision: 1,
  status: "draft",
  currency: "EUR",
  net_minor: 100_000,
  tax_minor: 19_000,
  gross_minor: 119_000,
  ai_generated: false,
  line_items: [],
  source: "manual",
  captured_by: "human:u1",
  created_at: "2026-06-01T00:00:00Z",
  updated_at: "2026-06-01T00:00:00Z",
};

it.each([
  ["en", "OFF-0001 · version 1", "Draft"],
  ["de", "OFF-0001 · Version 1", "Entwurf"],
] as const)(
  "words a draft offer's status in %s",
  (locale: Locale, title, word) => {
    render(
      <StoryProviders locale={locale}>
        <OffersPanel
          offers={[draftOffer]}
          creating={false}
          locale={locale}
          dealCurrency="EUR"
          onCreate={() => undefined}
        />
      </StoryProviders>,
    );

    const item = screen.getByRole("button", { name: title }).closest("li");
    if (item === null) throw new Error("the offer sits outside its list item");
    expect(within(item).getByText(word)).toBeInTheDocument();
    expect(within(item).queryByText("draft")).toBeNull();
  },
);
