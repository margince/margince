// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { dealShards } from "../e2e/sharding";

describe("dealShards", () => {
  it("deals a run of tests in turn over every shard", () => {
    expect(dealShards([1, 1, 1, 1, 1, 1, 1], 3)).toEqual([1, 2, 3, 1, 2, 3, 1]);
  });

  it("lets a skipped test ride along without taking a turn", () => {
    expect(dealShards([1, 0, 1, 1, 1], 3)).toEqual([1, 2, 2, 3, 1]);
  });

  it("fills the other shards behind a suite that moves whole", () => {
    expect(dealShards([4, 1, 1, 1, 1, 1], 2)).toEqual([1, 2, 2, 2, 2, 1]);
  });

  it("puts every test on one shard, the counts at most one apart", () => {
    const dealt = dealShards(new Array<number>(656).fill(1), 3);
    const counts = [1, 2, 3].map(
      (shard) => dealt.filter((each) => each === shard).length,
    );
    expect(counts).toEqual([219, 219, 218]);
  });
});
