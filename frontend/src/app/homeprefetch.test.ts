// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryObserver } from "@tanstack/react-query";
import { afterEach, expect, it, vi } from "vitest";
import { homeDealsOptions } from "../lib/homedeals";
import { createQueryClient, liveOnMount } from "../lib/queryclient";
import { homeDeals } from "../testing/home.fixtures";
import { meFixture, READS_RECORDS } from "../testing/mefixture";
import { mayReadHomeDeals, prefetchHome } from "./homeprefetch";

afterEach(() => vi.restoreAllMocks());

const SEAT = "seat-a";

const homeAnswer = homeDeals();

function dealsQuery(client: ReturnType<typeof createQueryClient>) {
  const query = client
    .getQueryCache()
    .find({ queryKey: homeDealsOptions(SEAT).queryKey, exact: true });
  if (!query) throw new Error("the home read is not in the cache");
  return query;
}

function answering() {
  return vi
    .spyOn(globalThis, "fetch")
    .mockImplementation(async () => Response.json(homeAnswer));
}

const pathsOf = (fetched: ReturnType<typeof answering>) =>
  fetched.mock.calls.map(
    ([input]) =>
      new URL(input instanceof Request ? input.url : String(input)).pathname,
  );

it("reads only the one home read, and lets Home's mount use its answer", async () => {
  const fetched = answering();
  const client = createQueryClient();
  prefetchHome(client, new Map(), SEAT);
  await vi.waitFor(() => expect(dealsQuery(client).state.data).toBeDefined());
  expect(pathsOf(fetched).every((path) => path.endsWith("/home/deals"))).toBe(
    true,
  );
  expect(liveOnMount(dealsQuery(client))).toBe(true);
});

it("prefetches nothing for the weekly view", () => {
  const fetched = vi.spyOn(globalThis, "fetch");
  prefetchHome(createQueryClient(), new Map([["view", "weekly"]]), SEAT);
  expect(fetched).not.toHaveBeenCalled();
});

it("starts the read only once the grant is known", () => {
  expect(mayReadHomeDeals(undefined)).toBe(false);
  expect(mayReadHomeDeals(meFixture({}))).toBe(false);
  expect(mayReadHomeDeals(meFixture({ allow: READS_RECORDS }))).toBe(true);
});

// The read hangs until its signal aborts, and the test hands back that signal.
function stubHangingRead(): () => AbortSignal | undefined {
  let signal: AbortSignal | undefined;
  vi.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
    const request = input instanceof Request ? input : new Request(input);
    signal = request.signal;
    return new Promise<Response>((_, reject) => {
      request.signal.addEventListener("abort", () =>
        reject(request.signal.reason),
      );
    });
  });
  return () => signal;
}

it("aborts the read when the reader leaves before Home renders", async () => {
  const read = stubHangingRead();
  const leave = prefetchHome(createQueryClient(), new Map(), SEAT);
  await vi.waitFor(() => expect(read()).toBeDefined());

  leave();
  await vi.waitFor(() => expect(read()?.aborted).toBe(true));
});

it("leaves the read running when Home already watches it", async () => {
  const read = stubHangingRead();
  const client = createQueryClient();
  const leave = prefetchHome(client, new Map(), SEAT);
  await vi.waitFor(() => expect(read()).toBeDefined());
  const home = new QueryObserver(client, homeDealsOptions(SEAT)).subscribe(
    () => undefined,
  );

  leave();
  expect(read()?.aborted).toBe(false);
  home();
});

it("lets go of the read once it answers", async () => {
  answering();
  const client = createQueryClient();
  prefetchHome(client, new Map(), SEAT);
  await vi.waitFor(() => expect(dealsQuery(client).state.data).toBeDefined());
  await vi.waitFor(() =>
    expect(dealsQuery(client).getObserversCount()).toBe(0),
  );
});

it("keeps one seat's prefetched read out of the next seat's key", async () => {
  answering();
  const client = createQueryClient();
  prefetchHome(client, new Map(), SEAT);
  await vi.waitFor(() => expect(dealsQuery(client).state.data).toBeDefined());
  expect(
    client.getQueryData(homeDealsOptions("seat-b").queryKey),
  ).toBeUndefined();
});

it.each([403, 503])(
  "shares a failed Home read (%i) until the next visit",
  async (status) => {
    const fetched = vi
      .spyOn(globalThis, "fetch")
      .mockImplementation(async () => Response.json({ status }, { status }));
    const client = createQueryClient();
    const leave = prefetchHome(client, new Map(), SEAT);
    await vi.waitFor(() =>
      expect(dealsQuery(client).state.status).toBe("error"),
    );
    const view = new QueryObserver(client, homeDealsOptions(SEAT));
    const stop = view.subscribe(() => undefined);
    expect(view.getCurrentResult().isError).toBe(true);
    expect(fetched).toHaveBeenCalledTimes(1);
    stop();
    leave();
    fetched.mockImplementation(async () => Response.json(homeAnswer));
    const exit = prefetchHome(client, new Map(), SEAT);
    await vi.waitFor(() =>
      expect(dealsQuery(client).state.data).toEqual(homeAnswer),
    );
    expect(fetched).toHaveBeenCalledTimes(2);
    exit();
    client.clear();
  },
);
