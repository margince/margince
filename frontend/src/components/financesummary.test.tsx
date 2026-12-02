/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { jsonResponse } from "../testing/story-utils";
import { type SyncWait, useFinanceSummary } from "./financesummary";

const BEFORE = "2026-11-02T09:00:00Z";
const AFTER = "2026-11-02T09:05:00Z";

type Reading = Readonly<{ state: string; last_synced_at: string }>;

// A source that answers readings in turn, the last one for every read after
// it, and counts the reads.
function stubSource(readings: readonly Reading[]) {
  let reads = 0;
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => {
      const reading = readings[Math.min(reads, readings.length - 1)];
      reads++;
      return jsonResponse(reading);
    }),
  );
  return { reads: () => reads };
}

function newWrapper(client: QueryClient) {
  return ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );
}

// Mounts the hook in a sync wait with nothing cached before it.
function mountWaiting(readings: readonly Reading[]) {
  const source = stubSource(readings);
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const wait = {
    syncedAt: BEFORE,
    since: Date.now(),
    until: Date.now() + 60_000,
  };
  renderHook(() => useFinanceSummary("company-1", true, wait), {
    wrapper: newWrapper(client),
  });
  return source;
}

async function advance(ms: number): Promise<void> {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
}

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("the finance summary waits for a queued sync", () => {
  it("keeps asking through an error that was there before the link", async () => {
    const source = mountWaiting([
      { state: "error", last_synced_at: BEFORE },
      { state: "error", last_synced_at: BEFORE },
      { state: "connected", last_synced_at: AFTER },
    ]);
    await advance(10_000);
    expect(source.reads()).toBe(3);
    await advance(10_000);
    expect(source.reads()).toBe(3);
  });

  it("stops at an error that follows a healthy reading", async () => {
    const source = mountWaiting([
      { state: "connected", last_synced_at: BEFORE },
      { state: "error", last_synced_at: BEFORE },
    ]);
    await advance(20_000);
    expect(source.reads()).toBe(2);
  });

  it("does not count the reading cached before the link as healthy", async () => {
    const source = stubSource([
      { state: "error", last_synced_at: BEFORE },
      { state: "error", last_synced_at: BEFORE },
      { state: "connected", last_synced_at: AFTER },
    ]);
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false, staleTime: Infinity } },
    });
    client.setQueryData(["finance-summary", "company-1"], {
      state: "unmapped",
      last_synced_at: BEFORE,
    });
    const view = renderHook(
      ({ wait }: { wait?: SyncWait }) =>
        useFinanceSummary("company-1", true, wait),
      { wrapper: newWrapper(client), initialProps: {} },
    );
    await advance(1_000);
    const now = Date.now();
    view.rerender({
      wait: { syncedAt: BEFORE, since: now, until: now + 60_000 },
    });
    await advance(10_000);
    expect(source.reads()).toBe(3);
  });
});
