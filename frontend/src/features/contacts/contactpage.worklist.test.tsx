// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { mount, view } from "../../testing/contactpage.testkit";
import { homeDeals } from "../../testing/home.fixtures";
import "../../testing/homepieces";
import { jsonResponse } from "../../testing/story-utils";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

it("opens Home's Worklist over the contact for an address that asks for it", async () => {
  window.location.hash = "#/contacts/p-1?queue=1";
  mount("overview", view, [], {
    "GET /home/deals": () => jsonResponse(homeDeals([], [])),
  });
  expect(
    await screen.findByRole("dialog", { name: en["brief.queue.title"] }),
  ).toBeTruthy();
});
