/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { homeDealsKeyFor } from "../lib/homedeals";
import { parseInstallHint } from "../lib/installhint";
import { readStoredJson, removeStored, STORAGE_KEYS } from "../lib/storage";
import { taskRow } from "../testing/brief.fixtures";
import { homeDeals } from "../testing/home.fixtures";
import { useTaskDone } from "./taskwrite";

afterEach(() => {
  cleanup();
  removeStored(STORAGE_KEYS.installHint);
  history.replaceState(null, "", "#/home");
  vi.unstubAllGlobals();
});

function answerPatch(status: number): void {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () =>
      status === 200
        ? Response.json({ id: "task-1", version: 2 })
        : Response.json(
            { code: "version_skew", detail: "The task changed." },
            { status },
          ),
    ),
  );
}

async function completeOn(hash: string): Promise<boolean> {
  history.replaceState(null, "", hash);
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const { result } = renderHook(() => useTaskDone("task-1", 1), {
    wrapper: ({ children }: Readonly<{ children: ReactNode }>) => (
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">{children}</LocaleProvider>
      </QueryClientProvider>
    ),
  });
  let completed = false;
  await act(async () => {
    completed = await result.current.complete();
  });
  return completed;
}

const taskDoneOnHome = () =>
  readStoredJson(STORAGE_KEYS.installHint, parseInstallHint)?.taskDone ?? false;

it("notes a task completed on Home for the install hint", async () => {
  answerPatch(200);
  expect(await completeOn("#/home")).toBe(true);
  expect(taskDoneOnHome()).toBe(true);
});

it("notes nothing for a task completed off Home", async () => {
  answerPatch(200);
  expect(await completeOn("#/worklist")).toBe(true);
  expect(taskDoneOnHome()).toBe(false);
});

it("notes nothing when the write is refused", async () => {
  answerPatch(409);
  expect(await completeOn("#/home")).toBe(false);
  expect(taskDoneOnHome()).toBe(false);
});

it("reads Home's day once after Done and reads no other Worklist page", async () => {
  answerPatch(200);
  history.replaceState(null, "", "#/home");
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const row = { source: "task", id: "task-1", category: "tasks" };
  const other = { source: "task", id: "task-2", category: "tasks" };
  const day = {
    pages: [
      {
        queue: [row, other],
        focus: {
          items: [row],
          total: 1,
          by_category: [{ category: "tasks", total: 1 }],
        },
      },
    ],
    pageParams: [undefined],
  };
  const handled = {
    pages: [{ receipts: [{ id: "r-1" }] }],
    pageParams: [undefined],
  };
  const homeKey: unknown[] = [
    ...homeDealsKeyFor(JSON.stringify(["seat-a", null, null])),
  ];
  const screenKey = ["worklist", "mine", "all", "", "today"];
  const handledKey = ["worklist", "handled"];
  client.setQueryData(
    homeKey,
    homeDeals([], [taskRow("task-1", "One"), taskRow("task-2", "Two")]),
  );
  // Home is edited and read again for the signed-in seat only.
  client.setQueryData(["me"], { user: { id: "seat-a" } });
  client.setQueryData(screenKey, day);
  client.setQueryData(handledKey, handled);
  const invalidate = vi.spyOn(client, "invalidateQueries");
  const { result } = renderHook(() => useTaskDone("task-1", 1), {
    wrapper: ({ children }: Readonly<{ children: ReactNode }>) => (
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">{children}</LocaleProvider>
      </QueryClientProvider>
    ),
  });
  let done = false;
  await act(async () => {
    done = await result.current.complete();
  });
  expect(done).toBe(true);
  const cache = client.getQueryCache();
  const touched = (key: unknown[]) =>
    invalidate.mock.calls.filter(([filters]) =>
      cache
        .findAll(filters)
        .some(
          (query) => JSON.stringify(query.queryKey) === JSON.stringify(key),
        ),
    ).length;
  expect(touched(homeKey)).toBe(1);
  expect(touched(handledKey)).toBe(0);
  expect(client.getQueryData(handledKey)).toEqual(handled);
  const screen = client.getQueryData<typeof day>(screenKey);
  expect(screen?.pages[0]?.queue).toEqual([other]);
  expect(screen?.pages[0]?.focus).toMatchObject({ items: [], total: 0 });
  expect(
    cache.find({ queryKey: screenKey, exact: true })?.state.fetchStatus,
  ).toBe("idle");
});
