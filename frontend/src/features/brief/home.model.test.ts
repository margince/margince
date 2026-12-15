// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { dealRow } from "../../testing/home.fixtures";
import { stateCounts } from "./home.model";

describe("stateCounts", () => {
  it("counts every state, the ones with no deal as nought", () => {
    const counts = stateCounts([
      dealRow("a", "act_now"),
      dealRow("b", "act_now"),
      dealRow("c", "waiting"),
    ]);
    expect(counts).toEqual({
      act_now: 2,
      suggested: 0,
      review: 0,
      scheduled: 0,
      waiting: 1,
    });
  });
});
