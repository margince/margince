/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { homeDeals } from "../testing/home.fixtures";
import { meFixture, READS_RECORDS } from "../testing/mefixture";
import { homeDealsOptions, useHomeDeals } from "./homedeals";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const seat = (id: string) => {
  const me = meFixture({ allow: READS_RECORDS });
  return { ...me, user: { ...me.user, id } };
};

it("never renders the previous seat's Home to the next seat", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(() => new Promise<Response>(() => undefined)),
  );
  const client = new QueryClient();
  client.setQueryData(["me"], seat("seat-a"));
  client.setQueryData(
    homeDealsOptions("seat-a").queryKey,
    homeDeals([], [], { as_of: "2026-08-31T06:00:00Z" }),
  );
  const seen: Array<string | undefined> = [];
  const { result } = renderHook(
    () => {
      const read = useHomeDeals();
      seen.push(read.data?.as_of);
      return read;
    },
    {
      wrapper: ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={client}>{children}</QueryClientProvider>
      ),
    },
  );
  expect(result.current.data?.as_of).toBe("2026-08-31T06:00:00Z");
  seen.length = 0;
  await act(async () => {
    client.setQueryData(["me"], seat("seat-b"));
    await new Promise((resolve) => setTimeout(resolve, 10));
  });
  expect(seen.length).toBeGreaterThan(0);
  expect(seen.every((as_of) => as_of === undefined)).toBe(true);
});
