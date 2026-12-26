// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Setting a row aside on Home: it leaves the cached read at once.

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { homeDealsKeyFor } from "../../lib/homedeals";
import { useSetDisposition } from "../../lib/worklistwrites";
import { taskRow } from "../../testing/brief.fixtures";
import { homeDeals } from "../../testing/home.fixtures";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("Hide on a Home row", () => {
  it("takes the row off the cached Home read and its count,", async () => {
    const client = new QueryClient({
      defaultOptions: { mutations: { retry: false } },
    });
    const key = homeDealsKeyFor(JSON.stringify(["seat-a", null, null]));
    // Home is edited for the signed-in seat only.
    client.setQueryData(["me"], { user: { id: "seat-a" } });
    client.setQueryData(
      key,
      homeDeals(
        [],
        [
          { ...taskRow("mail-1", "Reply"), source: "awaiting_reply" },
          { ...taskRow("mail-2", "Reply"), source: "awaiting_reply" },
        ],
      ),
    );
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(null, { status: 204 })),
    );
    const { result } = renderHook(() => useSetDisposition(), {
      wrapper: ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={client}>{children}</QueryClientProvider>
      ),
    });
    await act(() =>
      result.current.mutateAsync({
        activityId: "mail-1",
        source: "awaiting_reply",
        disposition: "dismissed" as never,
      }),
    );
    const home = client.getQueryData<ReturnType<typeof homeDeals>>(key);
    expect(home?.other_work.map((row) => row.id)).toEqual(["mail-2"]);
    expect(home?.counts.other_things).toBe(1);
  });
});
