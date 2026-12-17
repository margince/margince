/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import { en } from "../../i18n/en";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { render } from "../../testing/brief.testkit";
import { dealRow, homeDeals } from "../../testing/home.fixtures";
import { DailyDeals } from "./daily.deals";
import { DailyMoved, DailyWin } from "./daily.win";
import { drawerDeals } from "./home.drawerread";

afterEach(() => {
  cleanup();
  window.localStorage.clear();
  window.location.hash = "";
});

const read = { pending: false, refreshFailed: false, onRetry: () => {} };

// A colleague's deal with a dated follow-up: it has a fact to show.
const withFacts = (id: string, over: Partial<HomeDealRow> = {}) =>
  dealRow(id, "review", {
    name: `Deal ${id}`,
    reader_role: "account_owner",
    source: { kind: "follow_up", at: "2026-08-28T09:00:00Z" },
    ...over,
  });

// A colleague's deal with no source, colleague note or signal: nothing to show.
const bare = (id: string) =>
  dealRow(id, "review", {
    name: `Deal ${id}`,
    reader_role: "account_owner",
    source: { kind: "none" },
  });

const detailsButtons = () =>
  screen.queryAllByRole("button", { name: en["daily.deals.details"] });

const milestone = {
  event_id: "ev-1",
  record_type: "deal" as const,
  record_id: "won-1",
  record_name: "Fleet renewal",
  occurred_at: "2026-08-30T10:00:00Z",
  kind: "won" as const,
};

it("closes every row with the section's command, a row opened by hand too", async () => {
  const user = userEvent.setup();
  render(
    <DailyDeals
      data={homeDeals([withFacts("a"), withFacts("b", { rank: 2 })])}
      read={read}
      full
    />,
  );
  const [first] = detailsButtons();
  if (!first) throw new Error("no Details control");
  await user.click(first);
  expect(first.getAttribute("aria-expanded")).toBe("true");

  await user.click(
    screen.getByRole("button", { name: en["daily.deals.allDetails"] }),
  );
  expect(detailsButtons().map((b) => b.getAttribute("aria-expanded"))).toEqual([
    "true",
    "true",
  ]);

  await user.click(
    screen.getByRole("button", { name: en["daily.deals.hideDetails"] }),
  );
  expect(detailsButtons().map((b) => b.getAttribute("aria-expanded"))).toEqual([
    "false",
    "false",
  ]);
});

it("keeps the command when only colleagues' deals are listed", () => {
  render(<DailyDeals data={homeDeals([withFacts("a")])} read={read} />);
  expect(
    screen.getByRole("button", { name: en["daily.deals.allDetails"] }),
  ).not.toBeNull();
});

it("draws no Details control on a row without facts", () => {
  render(
    <DailyDeals
      data={homeDeals([bare("a"), withFacts("b", { rank: 2 })])}
      read={read}
      full
    />,
  );
  expect(detailsButtons()).toHaveLength(1);
});

it("draws no section command when no row has facts", () => {
  render(<DailyDeals data={homeDeals([bare("a")])} read={read} full />);
  expect(detailsButtons()).toHaveLength(0);
  expect(
    screen.queryByRole("button", { name: en["daily.deals.allDetails"] }),
  ).toBeNull();
});

it("shows a reviewed forecast of 0% and nothing for a deal without one", () => {
  render(
    <DailyDeals
      data={homeDeals(
        [
          bare("a"),
          { ...bare("b"), rank: 2, win_probability: 0 },
          { ...bare("c"), rank: 3, win_probability: 40 },
        ],
        [],
        {
          review: {
            coverage: "complete",
            as_of: "2026-08-31T05:00:00Z",
            decisions: [],
          },
        },
      )}
      read={read}
      full
    />,
  );
  const rows = screen.getAllByRole("listitem");
  const ring = (row: HTMLElement) =>
    row.querySelector(".daily-deal-forecast .probability-ring")?.textContent ??
    null;
  expect(rows.map(ring)).toEqual([
    null,
    `${en["deal.winProbability"]}: 0%`,
    `${en["deal.winProbability"]}: 40%`,
  ]);
});

it("lists five deals on the front page and counts every one in See all", async () => {
  const user = userEvent.setup();
  const deals = Array.from({ length: 7 }, (_, at) => bare(`d${at}`)).map(
    (row, at) => ({ ...row, rank: at + 1 }),
  );
  render(<DailyDeals data={homeDeals(deals)} read={read} />);
  expect(
    screen.getAllByRole("heading", { level: 4 }).map((h) => h.textContent),
  ).toEqual(["Deal d0", "Deal d1", "Deal d2", "Deal d3", "Deal d4"]);
  await user.click(screen.getByRole("button", { name: "See all 7 deals" }));
  expect(window.location.hash).toContain("daily=deals");
});

it("gives the Deals page no summary column, whatever it is handed", () => {
  render(
    <DailyDeals
      data={homeDeals([bare("a")], [], { progress: [milestone] })}
      read={read}
      aside={<p>Summary</p>}
      full
    />,
  );
  expect(screen.queryByRole("complementary")).toBeNull();
  expect(screen.queryByText("Summary")).toBeNull();
});

it("draws neither the milestone nor the recap on a day without progress", () => {
  const day: HomeDeals = homeDeals([bare("a")], [], { progress: [] });
  const { container } = render(
    <>
      <DailyWin data={day} reads={false} />
      <DailyMoved data={day} reads={false} />
    </>,
  );
  expect(container.innerHTML).toBe("");
});

it("titles the recap by what the reader moved forward", () => {
  const day = homeDeals([], [], { progress: [milestone] });
  render(<DailyMoved data={day} reads={false} />);
  const recap = screen.getByRole("region", {
    name: en["daily.moved.title"],
  });
  expect(within(recap).getByText("Fleet renewal")).not.toBeNull();
});

it("includes owned preview rows once without adding colleagues or changing today's work", () => {
  const data = homeDeals([
    dealRow("a", "waiting"),
    dealRow("b", "review"),
    bare("c"),
  ]);
  const rows = drawerDeals(data, [
    { kind: "deal", key: "deal:b", deal: data.deals[1] },
  ]);
  expect(rows.map((row) => row.key)).toEqual(["deal:b", "deal:a"]);
});

it("distinguishes an unpriced deal from a zero and hides the total when an amount is masked", () => {
  const day = homeDeals([
    dealRow("zero", "waiting", {
      amount: { currency: "EUR", amount_minor: 0 },
    }),
    dealRow("unknown", "review", { amount: undefined }),
  ]);
  day.header.amount_total_minor = 0;
  const { rerender } = render(<DailyDeals data={day} read={read} />);
  expect(screen.getByText(/1 of 2 valued/)).toBeTruthy();
  rerender(
    <DailyDeals
      data={{
        ...day,
        header: { ...day.header, masked_amounts_left_out: true },
      }}
      read={read}
    />,
  );
  expect(screen.queryByText(/1 of 2 valued/)).toBeNull();
});
