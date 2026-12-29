/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, type Mock, vi } from "vitest";
import { App } from "../../App";
import { en } from "../../i18n/en";
import { memoryStorage, teardownApp } from "../../testing/appharness";
import { meFixture } from "../../testing/mefixture";
import {
  jsonResponse,
  pressProfileSave,
  render,
  settingsBackend,
} from "../../testing/settings.testkit";
// Loaded while the file is collected, so no case waits on a screen's first import.
import "../../App.settings";
import "../../features/settings/account-settings";
import "./settings";

beforeEach(() => {
  vi.stubGlobal("localStorage", memoryStorage());
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
  window.location.hash = "#/settings/account";
});

afterEach(teardownApp);

const unavailable = () => jsonResponse({ code: "service_unavailable" }, 503);

// The whole app, because the boundary around it is what a refused session read
// replaces. `answers` are the endpoints below /v1/me once the outage starts.
async function openAccount(user: UserEvent) {
  const backend = settingsBackend();
  let answers: Readonly<Record<string, () => Response>> = {};
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input instanceof Request ? input.url : input);
      const path = /\/v1\/me(\/[a-z-]+)?$/.exec(url);
      const outage = path ? answers[path[1] ?? "/"] : undefined;
      return outage ? outage() : backend(input);
    }),
  );
  render(<App />);
  const display = await screen.findByRole("textbox", {
    name: en["settings.displayName"],
  });
  const greeting = screen.getByRole("textbox", {
    name: en["settings.greetingName"],
  });
  await waitFor(() => expect(display).not.toHaveValue(""));
  await user.clear(display);
  await user.type(display, "Grace Hopper");
  await user.type(greeting, "Grace");
  return {
    display,
    greeting,
    startOutage: (next: typeof answers) => {
      answers = next;
    },
  };
}

// Settled once the session read has been refused and the app has drawn it.
async function afterRefusedRead(read: Mock) {
  await waitFor(() => expect(read).toHaveBeenCalled());
  await act(async () => {
    await Promise.all(read.mock.results.map((result) => result.value));
  });
}

it("keeps every draft on the page when its writes and the session read all fail", async () => {
  const user = userEvent.setup();
  const { display, greeting, startOutage } = await openAccount(user);
  const zone = screen.getByRole("combobox", {
    name: en["account.timezoneLabel"],
  });
  await user.click(zone);
  await user.keyboard("New York{Enter}");

  const read = vi.fn(unavailable);
  startOutage({
    "/": read,
    "/display-name": unavailable,
    "/timezone": unavailable,
  });
  await user.click(pressProfileSave());
  await afterRefusedRead(read);

  expect(display).toBeInTheDocument();
  expect(display).toHaveValue("Grace Hopper");
  expect(greeting).toHaveValue("Grace");
  expect(zone).toHaveTextContent("New York");
});

it("keeps the greeting draft when the display name lands and all else fails", async () => {
  const user = userEvent.setup();
  const { display, greeting, startOutage } = await openAccount(user);
  const read = vi.fn(unavailable);
  startOutage({
    "/": read,
    "/display-name": () =>
      jsonResponse({ ...meFixture().user, display_name: "Grace Hopper" }),
    "/greeting-name": unavailable,
  });
  await user.click(pressProfileSave());
  await afterRefusedRead(read);

  expect(greeting).toBeInTheDocument();
  expect(greeting).toHaveValue("Grace");
  const bar = screen.getByRole("region", { name: en["saveBar.unsaved"] });
  expect(within(bar).getByRole("alert")).toBeVisible();
  await user.click(screen.getByRole("button", { name: en["saveBar.discard"] }));
  expect(display).toHaveValue("Grace Hopper");
  expect(greeting).toHaveValue("");
});
