/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { jsonResponse, stubApi } from "../../testing/brief.testkit";
import { homeDeals } from "../../testing/home.fixtures";
import { renderHome } from "../../testing/home.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

const tab = (key: "front" | "deals" | "week") =>
  screen.findByRole("button", { name: en[`daily.page.${key}`] });

it("opens last week as a page of the paper and comes back with the week kept", async () => {
  stubApi({
    "GET /home/deals": () => jsonResponse(homeDeals()),
    "GET /weekly-reviews/latest": () => new Response(null, { status: 204 }),
    "GET /weekly-reviews": () => jsonResponse({ weeks: [] }),
  });
  window.location.hash = "#/home?week=2026-11-16";
  const user = userEvent.setup();
  renderHome();
  await user.click(await tab("week"));
  expect(window.location.hash).toContain("view=weekly");
  expect((await tab("week")).getAttribute("aria-pressed")).toBe("true");
  // Last week's own title is the page's one heading.
  expect(await screen.findAllByRole("heading", { level: 1 })).toHaveLength(1);
  await user.click(await tab("deals"));
  expect(window.location.hash).toContain("daily=deals");
  expect(window.location.hash).toContain("week=2026-11-16");
  expect(window.location.hash).not.toContain("view=weekly");
  await user.click(await tab("front"));
  expect(window.location.hash).not.toContain("daily=");
  expect(await screen.findAllByRole("heading", { level: 1 })).toHaveLength(1);
});
