/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { dealRow, homeDeals } from "../testing/home.fixtures";
import { meFixture, READS_RECORDS } from "../testing/mefixture";
import { healthScope } from "./healthscopekey";
import {
  homeDealRowsOptions,
  homeDealsOptions,
  useHomeDeals,
  watchHomeAccess,
} from "./homedeals";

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
    homeDealsOptions(healthScope(seat("seat-a")) ?? "").queryKey,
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

it.each([401, 403, 503])(
  "handles cached Home after HTTP %i",
  async (status) => {
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    const options = homeDealsOptions("scope");
    const home = homeDeals([], []);
    client.setQueryData(options.queryKey, home);
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => Response.json({ status }, { status })),
    );
    await expect(
      client.fetchQuery({ ...options, staleTime: 0 }),
    ).rejects.toBeDefined();
    expect(client.getQueryData(options.queryKey)).toEqual(
      status === 503 ? home : undefined,
    );
    client.clear();
  },
);

it("expires protected data when a recheck hangs and rejects its late answer", async () => {
  vi.useFakeTimers();
  const client = new QueryClient({
    defaultOptions: { queries: { gcTime: Infinity } },
  });
  try {
    const options = { ...homeDealsOptions("scope"), staleTime: 0 };
    const home = homeDeals([], []);
    const held = Promise.withResolvers<Response>();
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValueOnce(Response.json(home))
        .mockReturnValueOnce(held.promise),
    );
    await client.fetchQuery(options);
    await vi.advanceTimersByTimeAsync(120_000);
    expect(client.getQueryData(options.queryKey)).toEqual(home);
    const late = client.fetchQuery(options);
    const cancelled = expect(late).rejects.toBeDefined();
    await vi.advanceTimersByTimeAsync(780_000);
    expect(client.getQueryData(options.queryKey)).toBeUndefined();
    held.resolve(Response.json(home));
    await cancelled;
    await vi.advanceTimersByTimeAsync(0);
    expect(client.getQueryData(options.queryKey)).toBeUndefined();
  } finally {
    client.clear();
    vi.useRealTimers();
  }
});

it.each(["deal", "folded", "prospects", "waiting"])(
  "withdraws cached rows when a loaded section loses %s",
  async (section) => {
    const client = new QueryClient();
    const options = { ...homeDealsOptions("scope"), staleTime: 0 };
    const board = homeDealRowsOptions("scope", ["a"]);
    const keep = dealRow("b", "waiting");
    const before = homeDeals(
      section === "deal" ? [dealRow("a", "waiting"), keep] : [keep],
    );
    const lead = { id: "a", name: "Buyer", score: 20 };
    if (section === "folded")
      before.leads.folded = { count: 1, entries: [lead] };
    if (section === "prospects") before.leads.prospects = [lead];
    if (section === "waiting")
      before.leads.waiting = [{ ...lead, replied_at: before.as_of }];
    const after = homeDeals([keep]);
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(Response.json(after)));
    client.setQueryData(options.queryKey, before);
    client.setQueryData(board.queryKey, {
      as_of: before.as_of,
      deals: before.deals,
    });
    await client.fetchQuery(options);
    expect(client.getQueryData(board.queryKey)).toBeUndefined();
    expect(client.getQueryData(options.queryKey)).toEqual(after);
    client.clear();
  },
);

it("withdraws the board in the same tab when a successful Home response loses advice", async () => {
  const client = new QueryClient();
  const options = { ...homeDealsOptions("scope"), staleTime: 0 };
  const board = homeDealRowsOptions("scope", ["deal"]);
  const before = homeDeals([], [], {
    review: {
      as_of: "2026-08-30T06:00:00Z",
      coverage: "complete",
      decisions: [],
    },
  });
  const after = homeDeals();
  const held = Promise.withResolvers<Response>();
  vi.stubGlobal(
    "fetch",
    vi
      .fn()
      .mockReturnValueOnce(held.promise)
      .mockResolvedValueOnce(Response.json(after)),
  );
  client.setQueryData(options.queryKey, before);
  client.setQueryData([...board.queryKey], { deals: [] });
  const late = client.fetchQuery({ ...board, staleTime: 0 });
  const cancelled = expect(late).rejects.toBeDefined();
  await client.fetchQuery(options);
  held.resolve(Response.json({ deals: [] }));
  await cancelled;
  expect(client.getQueryData(board.queryKey)).toBeUndefined();
  expect(client.getQueryData(options.queryKey)).toEqual(after);
  client.clear();
});

it("warns other tabs when the session loses deal access before Home answers", async () => {
  const postMessage = vi.fn();
  vi.stubGlobal(
    "BroadcastChannel",
    class {
      postMessage = postMessage;
      close = vi.fn();
    },
  );
  vi.stubGlobal(
    "fetch",
    vi.fn(() => new Promise<Response>(() => undefined)),
  );
  const client = new QueryClient();
  const before = seat("seller");
  client.setQueryData(["me"], before);
  const stop = watchHomeAccess(client);
  const view = renderHook(() => useHomeDeals(), {
    wrapper: ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    ),
  });
  try {
    expect(postMessage).not.toHaveBeenCalled();
    const limited = meFixture({ allow: { lead: ["read"] } });
    act(() => {
      client.setQueryData(["me"], {
        ...before,
        authorization: limited.authorization,
      });
    });
    await waitFor(() =>
      expect(postMessage).toHaveBeenCalledWith({ recheck: true }),
    );
    expect(postMessage).toHaveBeenCalledTimes(1);
    postMessage.mockClear();
    act(() => {
      client.setQueryData(["me"], seat("another"));
    });
    await waitFor(() =>
      expect(postMessage).toHaveBeenCalledWith({ recheck: false }),
    );
    expect(postMessage).toHaveBeenCalledTimes(1);
  } finally {
    view.unmount();
    stop();
    client.clear();
  }
});

it("keeps the verified review for a refresh hint and withdraws it for a role change", () => {
  let receive: ((event: MessageEvent) => void) | undefined;
  vi.stubGlobal(
    "BroadcastChannel",
    class {
      set onmessage(handler: (event: MessageEvent) => void) {
        receive = handler;
      }
      close = vi.fn();
    },
  );
  const client = new QueryClient();
  const stop = watchHomeAccess(client);
  const { queryKey } = homeDealsOptions("seller");
  const day = homeDeals([dealRow("a", "act_now")]);
  client.setQueryData(queryKey, day);
  receive?.(
    new MessageEvent("message", { data: { recheck: true, refreshOnly: true } }),
  );
  expect(client.getQueryState(queryKey)?.isInvalidated).toBe(true);
  expect(client.getQueryData(queryKey)).toEqual(day);
  receive?.(new MessageEvent("message", { data: { recheck: true } }));
  expect(client.getQueryData(queryKey)).toBeUndefined();
  stop();
  client.clear();
});
