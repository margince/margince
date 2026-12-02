/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { jsonResponse } from "../testing/story-utils";
import { useFinanceSummary } from "./financesummary";

const BEFORE = "2026-11-02T09:00:00Z";
const AFTER = "2026-11-02T09:05:00Z";

type Reading = Readonly<{ state: string; last_synced_at: string }>;

// Mounts the hook in a sync wait whose source answers readings in turn, the
// last one for every read after it, and counts the reads.
function mountWaiting(readings: readonly Reading[]) {
  let reads = 0;
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => {
      const reading = readings[Math.min(reads, readings.length - 1)];
      reads++;
      return jsonResponse(reading);
    }),
  );
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );
  const wait = { syncedAt: BEFORE, until: Date.now() + 60_000 };
  renderHook(() => useFinanceSummary("company-1", true, wait), { wrapper });
  return { reads: () => reads };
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
});
