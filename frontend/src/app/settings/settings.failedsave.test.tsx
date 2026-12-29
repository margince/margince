/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { App } from "../../App";
import { en } from "../../i18n/en";
import { memoryStorage, teardownApp } from "../../testing/appharness";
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

// The whole app, because the boundary around it is what a failed /me replaces.
it("keeps every draft on the page when its writes and the session read all fail", async () => {
  const user = userEvent.setup();
  const backend = settingsBackend();
  let down = false;
  const refused: string[] = [];
  let failedReads = 0;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input instanceof Request ? input.url : input);
      if (down && /\/me\/(display-name|timezone)$/.test(url)) {
        refused.push(url.slice(url.lastIndexOf("/") + 1));
        return jsonResponse({ code: "service_unavailable" }, 503);
      }
      if (down && url.endsWith("/v1/me")) {
        failedReads += 1;
        return jsonResponse({ code: "service_unavailable" }, 503);
      }
      return backend(input);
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
  const zone = screen.getByRole("combobox", {
    name: en["account.timezoneLabel"],
  });
  await user.clear(display);
  await user.type(display, "Grace Hopper");
  await user.type(greeting, "Grace");
  await user.click(zone);
  await user.keyboard("New York{Enter}");
  expect(zone).toHaveTextContent("New York");

  down = true;
  await user.click(pressProfileSave());
  await screen.findAllByRole("alert");

  expect(refused.sort()).toEqual(["display-name", "timezone"]);
  // One failed read is enough to put the unavailable screen over the page.
  expect(failedReads).toBe(0);
  expect(display).toBeInTheDocument();
  expect(display).toHaveValue("Grace Hopper");
  expect(greeting).toHaveValue("Grace");
  expect(zone).toHaveTextContent("New York");
});
