// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { browserZone } from "../../format/timezone";
import type { HomeDeals } from "../../lib/homedeals";
import { dealRow, homeDeals } from "../../testing/home.fixtures";
import { dailyFront } from "./daily.model";
import { leadKey } from "./daily.quiet";
import { buildQueue } from "./home.queue";

const FIRST = "7c1e2d3f-5a6b-4c7d-8e9f-000000000001";
const SECOND = "7c1e2d3f-5a6b-4c7d-8e9f-000000000002";
const deals = [
  dealRow(FIRST, "act_now", { rank: 1 }),
  dealRow(SECOND, "act_now", { rank: 2 }),
];

const keyOf = (data: HomeDeals, stale = false) => {
  const queue = buildQueue(data, 0, "en", browserZone());
  return leadKey(data, dailyFront(data, queue, stale), queue, stale);
};

it("is the review's first pick, on an old answer too", () => {
  const day = homeDeals(deals, [], {
    review: {
      coverage: "complete",
      first: `deal:${SECOND}`,
      decisions: [
        { obligation: `deal:${SECOND}`, action: "act", why: "Reply today." },
      ],
    },
  });
  expect(keyOf(day)).toBe(`deal:${SECOND}`);
  expect(keyOf(day, true)).toBe(`deal:${SECOND}`);
});

it("is the queue's first row while the review is not there yet, unless the card says Home is out of date", () => {
  const day = homeDeals(deals, [], {
    review: { coverage: "pending", decisions: [] },
  });
  expect(keyOf(day)).toBe(`deal:${FIRST}`);
  expect(keyOf(day, true)).toBeUndefined();
});

it("is the deal whose failed mail the card names, if the queue holds it", () => {
  const bounced = (counts_for_today: boolean) =>
    homeDeals([
      ...deals.slice(0, 1),
      dealRow(SECOND, "review", {
        rank: 2,
        counts_for_today,
        source: { kind: "follow_up", delivery_issue: "bounced" },
      }),
    ]);
  expect(keyOf(bounced(true))).toBe(`deal:${SECOND}`);
  expect(keyOf(bounced(false))).toBeUndefined();
});

it("is nothing when the card names no item", () => {
  expect(keyOf(homeDeals(deals))).toBeUndefined();
});
