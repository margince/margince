/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { dealRow, homeDeals } from "../../testing/home.fixtures";
import { BriefScreen } from "./brief";

vi.mock("./brief.deferred", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./brief.deferred")>()),
  warmWhenIdle: () => {},
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  window.location.hash = "";
});

// Midday, so a day away is the same calendar day in any zone a test runs in.
const NOON = Date.parse("2026-12-15T12:00:00Z");
const daysFromNow = (days: number) =>
  new Date(NOON + days * 86_400_000).toISOString();

function dealsPane(): HTMLElement {
  return screen.getByRole("region", { name: en["home.deals.title"] });
}

it("prints the head of the queue as stories, briefs five more, then a line for the rest and one for those that wait", async () => {
  const urgent = ["a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k"].map(
    (id, rank) => dealRow(id, "act_now", { rank }),
  );
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals([
          ...urgent,
          dealRow("w", "waiting", { rank: 12 }),
          dealRow("s", "scheduled", { rank: 13 }),
        ]),
      ),
  });
  const user = userEvent.setup();
  render(<BriefScreen />);
  expect(await screen.findByText("2 more need you")).toBeTruthy();
  const stories = screen.getByRole("region", {
    name: en["home.daily.frontPage"],
  });
  expect(within(stories).getByRole("button", { name: "Deal a" })).toBeTruthy();
  expect(
    within(dealsPane()).queryByRole("button", { name: "Deal a" }),
  ).toBeNull();
  expect(screen.getByText("1 waiting and 1 scheduled")).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Deal j" })).toBeNull();
  const shows = within(dealsPane()).getAllByRole("button", {
    name: new RegExp(`^${en["home.fold.show"]} `),
  });
  await user.click(shows[0] as HTMLElement);
  expect(await screen.findByRole("button", { name: "Deal k" })).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Deal w" })).toBeNull();
});

it("opens the Worklist from a state's count in the index line", async () => {
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(homeDeals([dealRow("w", "waiting", { rank: 1 })])),
  });
  const user = userEvent.setup();
  render(<BriefScreen />);
  const index = await screen.findByRole("list", {
    name: en["home.index.label"],
  });
  await user.click(within(index).getByRole("button", { name: /^Waiting/ }));
  expect(await screen.findByRole("dialog")).toBeTruthy();
});

it("says three deals with one sentence once, by what they wait on, and names them on Show", async () => {
  const sentence = {
    text: "Has news since 11 Dec.",
    made_by: "rule",
    made_at: "2026-08-31T05:00:00Z",
  } as const;
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals(
          ["a", "b", "c", "d", "e", "f", "g"].map((id, rank) =>
            dealRow(id, "review", { rank, sentence }),
          ),
        ),
      ),
  });
  render(<BriefScreen />);
  const fold = await screen.findByText("3 more to review");
  expect(screen.queryByRole("button", { name: "Deal e" })).toBeNull();
  const user = userEvent.setup();
  await user.click(
    within(fold.closest("p") ?? document.body).getByRole("button", {
      name: new RegExp(`^${en["home.fold.show"]} `),
    }),
  );
  for (const name of ["Deal e", "Deal f", "Deal g"]) {
    expect(await screen.findByRole("button", { name })).toBeTruthy();
  }
});

it("names who, how and when in a story's byline, says how late a follow-up is, and leaves Margince's next look to the drawer", async () => {
  vi.useFakeTimers({ now: NOON, toFake: ["Date"] });
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals([
          dealRow("late", "act_now", {
            rank: 0,
            source: {
              kind: "request",
              party: { id: "p1", name: "Jack Zhang" },
              activity_kind: "email",
              at: daysFromNow(-1),
              ref: { type: "activity", id: "act-1" },
            },
            due: { at: daysFromNow(-3), has_time: false, owner: "seller" },
          }),
          dealRow("look", "review", {
            rank: 1,
            due: { at: daysFromNow(1), has_time: false, owner: "margince" },
          }),
        ]),
      ),
  });
  render(<BriefScreen />);
  const party = await screen.findByRole("button", { name: "Jack Zhang" });
  expect(party.parentElement?.textContent).toContain(
    "Jack Zhang · mail · received",
  );
  const stories = screen.getByRole("region", {
    name: en["home.daily.frontPage"],
  });
  expect(stories.textContent).toMatch(/3\s+days\s+late/);
  expect(stories.textContent).not.toContain("Margince checks again");
});
