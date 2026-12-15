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
// An open deal draws none: its stage chip already says where it stands.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it.each([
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

it("draws no status pill on an open deal, whose stage chip says where it stands", async () => {
  const current = deal({ id: "d1", status: "open" });
  vi.stubGlobal("fetch", stubBackend([current], { single: current }));
  render(<DealScreen id="d1" />);

  const name = await screen.findByRole("heading", {
    level: 1,
    name: "Fleet retrofit",
  });
  const header = name.closest("header");
  if (header === null)
    throw new Error("the deal's name sits outside its header");
  await waitFor(() =>
    expect(header.querySelector(".record-split-pills")).not.toBeNull(),
  );
  expect(within(header).queryByText(en["deals.statusOpen"])).toBeNull();
});
