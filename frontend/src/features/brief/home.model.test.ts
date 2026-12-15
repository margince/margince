// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { dealRow } from "../../testing/home.fixtures";
import { barSegments } from "./home.model";

describe("barSegments", () => {
  it("sizes each deal by its amount when every amount is in one currency", () => {
    const segments = barSegments([
      dealRow("a", "act_now", {
        amount: { amount_minor: 300, currency: "EUR" },
      }),
      dealRow("b", "review", {
        amount: { amount_minor: 100, currency: "EUR" },
      }),
    ]);
    expect(segments.map((segment) => segment.weight)).toEqual([300, 100]);
  });

  it("gives every deal one share when the amounts are in two currencies", () => {
    const segments = barSegments([
      dealRow("a", "act_now", {
        amount: { amount_minor: 52_000_000, currency: "USD" },
      }),
      dealRow("b", "review", {
        amount: { amount_minor: 100, currency: "EUR" },
      }),
    ]);
    expect(segments.map((segment) => segment.weight)).toEqual([1, 1]);
  });
});
