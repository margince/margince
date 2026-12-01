/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { DealScreen } from "./deals";
import { type Deal, deal, render, stubBackend } from "./deals.testkit";

// The status pill beside the deal's name is the one status badge every screen
// draws. A status this build has no word for is shown as sent, never blanked.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it.each([
  ["open", en["deals.statusOpen"]],
  ["won", en["deals.statusWon"]],
  ["lost", en["deals.statusLost"]],
  ["on_hold", "on_hold"],
])("words a %s deal's status in its header as %s", async (status, words) => {
  const current = deal({ id: "d1", status: status as Deal["status"] });
  vi.stubGlobal("fetch", stubBackend([current], { single: current }));
  render(<DealScreen id="d1" />);

  const name = await screen.findByRole("heading", {
    level: 1,
    name: "Fleet retrofit",
  });
  const header = name.closest("header");
  if (header === null)
    throw new Error("the deal's name sits outside its header");
  await waitFor(() => expect(within(header).getByText(words)).toBeTruthy());
});
