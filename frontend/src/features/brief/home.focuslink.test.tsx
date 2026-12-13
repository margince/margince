/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { homeDeals, taskRow } from "../../testing/home.fixtures";
import { BriefScreen } from "./brief";

vi.mock("./brief.deferred", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./brief.deferred")>()),
  warmWhenIdle: () => {},
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

const customerReply = {
  ...taskRow("m1", "Reply to Anna"),
  source: "customer_waiting" as const,
};

function answer() {
  stubApi({
    "GET /home/deals": () => jsonResponse(homeDeals([], [customerReply])),
  });
}

it("opens the item a morning mail links, then clears the dial", async () => {
  answer();
  window.location.hash = "#/home?focus=customer_waiting-m1";
  render(<BriefScreen />);
  await waitFor(() =>
    expect(screen.getAllByRole("dialog").length).toBeGreaterThan(0),
  );
  await waitFor(() => expect(window.location.hash).not.toContain("focus="));
});

it("opens nothing and clears the dial for an item the day no longer lists", async () => {
  answer();
  window.location.hash = "#/home?focus=customer_waiting-gone";
  render(<BriefScreen />);
  await waitFor(() => expect(window.location.hash).not.toContain("focus="));
  expect(screen.queryByRole("dialog")).toBeNull();
});
