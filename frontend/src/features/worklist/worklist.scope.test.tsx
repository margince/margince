// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { day, renderWorklist, stub } from "../../testing/worklist.testkit";
import { WorklistScreen } from "./worklist";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

it("lets the scope dial leave the unassigned address", async () => {
  window.location.hash = "#/worklist/unassigned";
  stub(
    day({ scope: "unassigned", scope_options: ["mine", "team", "unassigned"] }),
  );
  const fallback = globalThis.fetch;
  const scopes: string[] = [];
  vi.stubGlobal(
    "fetch",
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = new URL(
        input instanceof Request ? input.url : String(input),
        "https://test.local",
      );
      if (url.pathname.endsWith("/worklist"))
        scopes.push(url.searchParams.get("scope") ?? "");
      return fallback(input, init);
    },
  );
  renderWorklist("en", "unassigned");
  await waitFor(() => expect(scopes).toContain("unassigned"));
  await userEvent.click(
    await screen.findByRole("button", { name: en["worklist.scope.mine"] }),
  );
  await waitFor(() => expect(scopes).toContain("mine"));
  await userEvent.click(
    screen.getByRole("button", { name: en["worklist.scope.team"] }),
  );
  await waitFor(() => expect(scopes).toContain("team"));
});

// Home's drawer draws the view tabs first and whose work at the row's end, as
// one button whose panel holds the scope dial.
it("puts the drawer's scope dial behind one button after its views", async () => {
  stub(day({ scope_options: ["mine", "unassigned", "team", "all"] }));
  const fallback = globalThis.fetch;
  const scopes: string[] = [];
  vi.stubGlobal(
    "fetch",
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = new URL(
        input instanceof Request ? input.url : String(input),
        "https://test.local",
      );
      if (url.pathname.endsWith("/worklist"))
        scopes.push(url.searchParams.get("scope") ?? "");
      return fallback(input, init);
    },
  );
  render(
    <QueryClientProvider client={new QueryClient()}>
      <LocaleProvider initial="en">
        <WorklistScreen embedded />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  const face = await screen.findByRole("button", {
    name: new RegExp(
      `^${en["worklist.scope.mine"]}\\W+${en["worklist.owner.mine"]}$`,
    ),
  });
  const today = screen.getByRole("button", {
    name: new RegExp(`^${en["worklist.view.today"]}`),
  });
  expect(
    today.compareDocumentPosition(face) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
  expect(
    screen.queryByRole("button", { name: en["worklist.scope.team"] }),
  ).toBeNull();
  await userEvent.click(face);
  await userEvent.click(
    await screen.findByRole("button", { name: en["worklist.scope.team"] }),
  );
  await waitFor(() => expect(scopes).toContain("team"));
});
