// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import {
  germanTask,
  serveTranslatedTitle,
} from "../../testing/translatedtitle.testkit";
import { WorklistRow } from "./worklist.row";

const client = new QueryClient();
beforeEach(() => serveTranslatedTitle(client));
afterEach(() => {
  cleanup();
  client.clear();
  vi.unstubAllGlobals();
});

const draw = (row: ReactElement) =>
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{row}</LocaleProvider>
    </QueryClientProvider>,
  );

it("retains the linked record's name beside a translated task title", async () => {
  draw(<WorklistRow owner="" item={germanTask} />);
  const title = await screen.findByText("Review the contract");
  expect(screen.queryByText("Den Vertrag prüfen")).toBeNull();
  expect(screen.getByRole("button", { name: "Example Deal" })).toBeTruthy();
  expect(title.closest(".work-row-detail")?.textContent).toMatch(/no owner$/);
});

it("names a task without a record by its translated title", async () => {
  draw(<WorklistRow owner="" item={{ ...germanTask, subject: undefined }} />);
  expect(
    await screen.findByRole("button", { name: /^Review the contract/ }),
  ).toBeTruthy();
});
