/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { Panel } from "../../design-system/panel";
import { narratedWeek, type WeeklyReview } from "../../testing/brief.fixtures";
import { StoryProviders } from "../../testing/story-utils";
import {
  ClosedDeals,
  ClosedTotal,
  MovedCount,
  MovedDeals,
} from "./brief.weekly.deals";

afterEach(cleanup);

// The won deal closed at a stated amount; the lost one names none.
const week: WeeklyReview = {
  ...narratedWeek,
  deals: narratedWeek.deals.map((deal) =>
    deal.outcome === "won"
      ? { ...deal, amount_minor_at_close: 96_500_00, currency_at_close: "EUR" }
      : deal,
  ),
};

it("lists won and lost deals with their outcome and amount, and a moved deal with its stage", () => {
  render(
    <StoryProviders>
      <Panel title="Closed deals" titleAction={<ClosedTotal review={week} />}>
        <ClosedDeals
          review={week}
          deals={week.deals.filter((deal) => deal.outcome !== "moved")}
        />
      </Panel>
      <Panel
        title="Pipeline movement"
        titleAction={<MovedCount count={week.counts.deals_moved} />}
      >
        <MovedDeals
          deals={week.deals.filter((deal) => deal.outcome === "moved")}
        />
      </Panel>
    </StoryProviders>,
  );
  expect(
    screen.getByRole("link", { name: "Weber Rahmenvertrag" }),
  ).toBeTruthy();
  expect(screen.getByText("won")).toBeTruthy();
  expect(screen.getByText("lost")).toBeTruthy();
  expect(screen.getByText("€96,500.00")).toBeTruthy();
  expect(screen.getByText("—")).toBeTruthy();
  expect(screen.getByText("Proposal sent")).toBeTruthy();
  expect(screen.getByText(/Won .* · Lost /)).toBeTruthy();
});
