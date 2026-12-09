/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import {
  onlineManager,
  QueryClient,
  QueryClientProvider,
} from "@tanstack/react-query";
import { act, cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { SetupCheckDialog } from "./connectors.setupcheck";

afterEach(() => {
  onlineManager.setOnline(true);
  cleanup();
});

// A check can spend a provider's token, so it runs once per press and never
// on its own.
function open(run: () => Promise<string>) {
  const client = new QueryClient();
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider>
        <SetupCheckDialog
          name="Shop OA"
          checking={en["connectors.zalo.checking"]}
          queryKey={["setup-check-test"]}
          run={run}
          facts={(answer) => <p>{answer}</p>}
          onClose={() => undefined}
        />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

const checkAgain = () =>
  screen.getByRole("button", { name: en["connectors.check.again"] });

it("refuses a second press while the check runs", async () => {
  const run = vi.fn(() => new Promise<string>(() => undefined));
  open(run);
  const user = userEvent.setup({ delay: null });
  expect(
    await screen.findByText(en["connectors.zalo.checking"], { selector: "p" }),
  ).toBeVisible();
  expect(checkAgain()).toHaveAttribute("aria-disabled", "true");
  await user.click(checkAgain());
  expect(run).toHaveBeenCalledTimes(1);
});

it("does not check again when the browser comes back online", async () => {
  const run = vi.fn(async () => en["connectors.zalo.check.renewed"]);
  open(run);
  expect(
    await screen.findByText(en["connectors.zalo.check.renewed"]),
  ).toBeVisible();
  act(() => onlineManager.setOnline(false));
  act(() => onlineManager.setOnline(true));
  expect(run).toHaveBeenCalledTimes(1);
  const user = userEvent.setup({ delay: null });
  await user.click(checkAgain());
  expect(run).toHaveBeenCalledTimes(2);
});
