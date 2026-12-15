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

it("shows five deals that need the reader, then a line for the rest and one for those that wait", async () => {
  const urgent = ["a", "b", "c", "d", "e", "f", "g"].map((id, rank) =>
    dealRow(id, "act_now", { rank }),
  );
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals([
          ...urgent,
          dealRow("w", "waiting", { rank: 8 }),
          dealRow("h", "scheduled", { rank: 9 }),
        ]),
      ),
  });
  const user = userEvent.setup();
  render(<BriefScreen />);
  expect(await screen.findByText("2 more need you")).toBeTruthy();
  expect(screen.getByText("2 waiting or scheduled")).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Deal f" })).toBeNull();
  const shows = within(dealsPane()).getAllByRole("button", {
    name: en["home.fold.show"],
  });
  await user.click(shows[0] as HTMLElement);
  expect(await screen.findByRole("button", { name: "Deal g" })).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Deal w" })).toBeNull();
});

it("shows a state's whole list when its filter is on", async () => {
  const urgent = ["a", "b", "c", "d", "e", "f", "g"].map((id, rank) =>
    dealRow(id, "act_now", { rank }),
  );
  stubApi({ "GET /home/deals": () => jsonResponse(homeDeals(urgent)) });
  const user = userEvent.setup();
  render(<BriefScreen />);
  await user.click(await screen.findByRole("button", { name: /^Act now/ }));
  expect(await screen.findByRole("button", { name: "Deal g" })).toBeTruthy();
  expect(screen.queryByText(/more need you/)).toBeNull();
});

it("says three deals with one sentence once and names them", async () => {
  const sentence = {
    text: "Has news since 11 Dec.",
    made_by: "rule",
    made_at: "2026-08-31T05:00:00Z",
  } as const;
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals(
          ["a", "b", "c"].map((id, rank) =>
            dealRow(id, "review", { rank, sentence }),
          ),
        ),
      ),
  });
  render(<BriefScreen />);
  expect(
    await screen.findByText("3 deals: Has news since 11 Dec."),
  ).toBeTruthy();
  expect(screen.getByText("Deal a, Deal b and Deal c")).toBeTruthy();
});

it("names who, how and when on the source line, says how late a follow-up is, and leaves Margince's next look to the drawer", async () => {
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
  expect(dealsPane().textContent).toContain("3\u00a0days\u00a0late");
  expect(dealsPane().textContent).not.toContain("Margince checks again");
});
