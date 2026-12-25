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
import { HomeQueueList } from "./home.queuelist";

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

it("names a row of the drawer by its record and the translated task title", async () => {
  draw(
    <HomeQueueList
      groups={[
        {
          key: "today",
          rows: [{ kind: "other", key: "task-1", item: germanTask }],
        },
      ]}
      selectedKey={undefined}
      onPick={() => undefined}
      lane="test"
    />,
  );
  expect(
    await screen.findByRole("button", {
      name: /^Example Deal Review the contract/,
    }),
  ).toBeTruthy();
});
