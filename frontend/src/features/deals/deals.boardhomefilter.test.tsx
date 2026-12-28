// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { openFilterValues } from "../../testing/listquery.testkit";
import { DealsScreen } from "./deals";
import { deal, render, stubBackend } from "./deals.testkit";

type HomeDealRow = components["schemas"]["HomeDealRow"];

// The board cut by Home's row of each deal: the state Home put it in and the
// kind of its main action. The cuts ride in the address, as the search does.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.history.replaceState(null, "", "/");
  localStorage.clear();
});

function rowOf(
  id: string,
  state: HomeDealRow["state"],
  kind?: "call" | "open_task",
): HomeDealRow {
  return {
    id,
    name: id,
    state,
    rank: 0,
    reader_role: "deal_owner",
    sentence: {
      text: `Sentence of ${id}.`,
      made_by: "rule",
      made_at: "2030-01-15T06:00:00Z",
    },
    source: { kind: "task" },
    action: kind ? { kind, label: { verb: kind } } : undefined,
    more_requests: 0,
    more_requests_at_least: false,
    mail_coverage_partial: false,
    new_since_brief: false,
    counts_for_today: true,
  } as HomeDealRow;
}

const DEALS = [
  deal({ id: "a", name: "Alpha deal", stage_id: "s1" }),
  deal({ id: "b", name: "Beta deal", stage_id: "s1" }),
  deal({ id: "c", name: "Gamma deal", stage_id: "s1" }),
];
const ROWS = [
  rowOf("a", "waiting"),
  rowOf("b", "act_now", "call"),
  rowOf("c", "waiting", "open_task"),
];

function show(hash: string, asked: string[] = [], rowsStatus = 200) {
  window.location.hash = hash;
  const backend = stubBackend(DEALS, { onDealsUrl: (url) => asked.push(url) });
  vi.stubGlobal("fetch", (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input instanceof Request ? input.url : input);
    if (url.includes("/home/deals/rows") && rowsStatus !== 200) {
      return Promise.resolve(
        new Response(JSON.stringify({ title: "Failed", status: rowsStatus }), {
          status: rowsStatus,
          headers: { "Content-Type": "application/problem+json" },
        }),
      );
    }
    if (url.includes("/home/deals/rows")) {
      return Promise.resolve(
        new Response(
          JSON.stringify({ as_of: "2030-01-15T06:00:00Z", deals: ROWS }),
          {
            status: 200,
            headers: { "Content-Type": "application/json" },
          },
        ),
      );
    }
    return backend(input, init);
  });
  return render(<DealsScreen />);
}

const hasCard = (name: string) => screen.queryByText(name) !== null;

it("shows the waiting deals when Home's Open pipeline names the state", async () => {
  show("#/deals?state=waiting");
  expect(await screen.findByText("Alpha deal")).toBeTruthy();
  expect(hasCard("Gamma deal")).toBe(true);
  expect(hasCard("Beta deal")).toBe(false);
});

it("cuts by the kind of the row's action, and writes the cut to the address", async () => {
  show("#/deals");
  expect(await screen.findByText("Beta deal")).toBeTruthy();
  // The cut is a filter in the Filters drawer, beside the query's own.
  const user = userEvent.setup();
  const values = await openFilterValues(user, "Next action");
  await user.click(within(values).getByRole("radio", { name: /^Open task/ }));
  await waitFor(() => expect(hasCard("Beta deal")).toBe(false));
  expect(hasCard("Gamma deal")).toBe(true);
  expect(window.location.hash).toContain("next=open_task");
});

it("keeps the search and the cut when the address comes back after a card was opened", async () => {
  const asked: string[] = [];
  show("#/deals?q=deal&state=waiting", asked);
  expect(await screen.findByText("Alpha deal")).toBeTruthy();
  const board = window.location.hash;
  window.location.hash = "#/deals/a";
  window.location.hash = board;
  await waitFor(() => expect(hasCard("Beta deal")).toBe(false));
  expect(hasCard("Gamma deal")).toBe(true);
  expect(
    asked.some(
      (url) => new URL(url, "https://t.l").searchParams.get("q") === "deal",
    ),
  ).toBe(true);
});

it("names a cut that holds no card", async () => {
  show("#/deals?state=scheduled");
  expect(await screen.findByText(/matches this cut/)).toBeTruthy();
});

it("keeps the cards and offers a retry when the rows could not be read", async () => {
  show("#/deals", [], 500);
  expect(await screen.findByText("Alpha deal")).toBeTruthy();
  expect(
    await screen.findByText(/recommendation could not be read/),
  ).toBeTruthy();
  expect(screen.getByRole("button", { name: "Retry" })).toBeTruthy();
  expect(hasCard("Beta deal")).toBe(true);
});
