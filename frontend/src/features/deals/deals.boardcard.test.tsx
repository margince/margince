/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient } from "@tanstack/react-query";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { de } from "../../i18n/de";
import { DealsScreen } from "./deals";
import { deal, render, stubBackend } from "./deals.testkit";

// A deal's card on the board, in German. Its menu moves it, and a won close
// asks first. A busy column reads on, and the table holds the board's deals.

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  window.history.replaceState(null, "", "/");
  localStorage.clear();
});

// The board's toast dismisses itself on a timer, so the clock is faked and
// every click moves it.
function fakeClockUser() {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  return userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
}

function renderGerman() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(<DealsScreen />, client, "de");
}

const menuTrigger = () =>
  screen.findByRole("button", { name: "Weitere Aktionen für Fleet retrofit" });

async function openCardMenu(user: ReturnType<typeof userEvent.setup>) {
  const trigger = await menuTrigger();
  await user.click(trigger);
  const panel = document.getElementById(
    trigger.getAttribute("aria-controls") ?? "",
  );
  if (!panel) throw new Error("the card's menu drew no panel");
  return within(panel);
}

function column(stageId: string) {
  const found = document.querySelector<HTMLElement>(
    `[data-stage="${stageId}"]`,
  );
  if (!found) throw new Error(`no column for stage ${stageId}`);
  return within(found);
}

it("asks before a won close in German, and Cancel moves nothing", async () => {
  const advances: unknown[] = [];
  vi.stubGlobal(
    "fetch",
    stubBackend([deal({})], {
      onAdvance: (body) => advances.push(body),
      // No signed contract, so the confirm asks how the deal was won.
      demandsWinEvidence: true,
    }),
  );
  const user = fakeClockUser();
  renderGerman();
  const menu = await openCardMenu(user);
  await user.click(
    await menu.findByRole("button", { name: de["deal.card.markWon"] }),
  );

  expect(
    await screen.findByText("In die Phase Won verschieben?"),
  ).toBeVisible();
  expect(await screen.findByText("Wie wurde der Deal gewonnen?")).toBeVisible();
  await user.click(screen.getByRole("button", { name: "Abbrechen" }));

  await waitFor(() =>
    expect(screen.queryByText("In die Phase Won verschieben?")).toBeNull(),
  );
  expect(advances).toEqual([]);
  expect(await menuTrigger()).toHaveAttribute("aria-expanded", "false");
  expect(
    column("s1").getByRole("link", { name: /Fleet retrofit/ }),
  ).toBeTruthy();
  expect(screen.queryByText(/^Als gewonnen abgeschlossen/)).toBeNull();
});

it("moves a deal to the stage its picker search finds, and says so in German", async () => {
  const rows = [deal({})];
  const advances: unknown[] = [];
  vi.stubGlobal(
    "fetch",
    stubBackend(rows, {
      onAdvance: (body) => {
        advances.push(body);
        rows[0] = deal({ stage_id: "s2", version: 5 });
      },
    }),
  );
  const user = fakeClockUser();
  renderGerman();
  const menu = await openCardMenu(user);
  await user.click(menu.getByRole("button", { name: de["deals.bulkStage"] }));
  await user.type(
    await screen.findByRole("combobox", { name: de["deals.bulkStagePick"] }),
    "Prop",
  );
  await user.click(await screen.findByRole("option", { name: "Proposal" }));

  expect(await screen.findByText("Nach Proposal verschoben")).toBeVisible();
  expect(advances).toEqual([{ to_stage_id: "s2" }]);
  await waitFor(() =>
    expect(
      column("s2").getByRole("link", { name: /Fleet retrofit/ }),
    ).toBeTruthy(),
  );
  expect(
    column("s1").queryByRole("link", { name: /Fleet retrofit/ }),
  ).toBeNull();
  expect(await menuTrigger()).toHaveAttribute("aria-expanded", "false");
});

it("draws the board's deals again as the table's rows, and the board goes", async () => {
  vi.stubGlobal(
    "fetch",
    stubBackend([
      deal({}),
      deal({ id: "d2", name: "Service contract", stage_id: "s2" }),
    ]),
  );
  const user = fakeClockUser();
  renderGerman();
  const card = () => document.querySelector('[data-deal="d1"]');
  await waitFor(() => expect(card()).not.toBeNull());
  expect(
    within(card() as HTMLElement).getByRole("link", { name: /Fleet retrofit/ }),
  ).toHaveAttribute("href", expect.stringMatching(/#\/deals\/d1$/));

  // On a wide window Board|Table stands in the toolbar's row beside View.
  await user.click(screen.getByRole("button", { name: de["deals.viewTable"] }));

  // A row's name leads with the initials its chip prints (WCAG 2.5.3).
  expect(
    await screen.findByRole("link", { name: /^SC\s*Service contract$/ }),
  ).toBeVisible();
  expect(
    screen.getByRole("link", { name: /^FR\s*Fleet retrofit$/ }),
  ).toBeVisible();
  expect(card()).toBeNull();
});

it("reads a busy column's next page from its own Mehr laden, and no other column offers one", async () => {
  vi.stubGlobal(
    "fetch",
    stubBackend([deal({ name: "First page deal" })], {
      nextPage: [deal({ id: "d2", name: "Second page deal" })],
    }),
  );
  const user = fakeClockUser();
  renderGerman();
  expect(await screen.findByText("First page deal")).toBeTruthy();
  expect(screen.getAllByRole("button", { name: "Mehr laden" })).toHaveLength(1);

  await user.click(column("s1").getByRole("button", { name: "Mehr laden" }));

  expect(await column("s1").findByText("Second page deal")).toBeTruthy();
  expect(column("s1").getByText("First page deal")).toBeTruthy();
  await waitFor(() =>
    expect(screen.queryByRole("button", { name: "Mehr laden" })).toBeNull(),
  );
});
