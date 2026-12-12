// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { afterEach, expect, it, vi } from "vitest";
import { homeDealsOptions } from "../lib/homedeals";
import { meFixture, READS_RECORDS } from "../testing/mefixture";
import { mayReadHomeDeals, prefetchHome } from "./homeprefetch";
import { createQueryClient, liveOnMount } from "./queryclient";

afterEach(() => vi.restoreAllMocks());

const homeAnswer = {
  as_of: "2026-11-01T08:00:00Z",
  deals: [],
  other_work: [],
  meetings: [],
};

function dealsQuery(client: ReturnType<typeof createQueryClient>) {
  const query = client
    .getQueryCache()
    .find({ queryKey: homeDealsOptions().queryKey, exact: true });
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
  prefetchHome(client, new Map());
  await vi.waitFor(() => expect(dealsQuery(client).state.data).toBeDefined());
  expect(pathsOf(fetched).every((path) => path.endsWith("/home/deals"))).toBe(
    true,
  );
  expect(liveOnMount(dealsQuery(client))).toBe(true);
});

it("prefetches nothing for the weekly view", () => {
  const fetched = vi.spyOn(globalThis, "fetch");
  prefetchHome(createQueryClient(), new Map([["view", "weekly"]]));
  expect(fetched).not.toHaveBeenCalled();
});

it("starts the read only once the grant is known", () => {
  expect(mayReadHomeDeals(undefined)).toBe(false);
  expect(mayReadHomeDeals(meFixture({}))).toBe(false);
  expect(mayReadHomeDeals(meFixture({ allow: READS_RECORDS }))).toBe(true);
});
