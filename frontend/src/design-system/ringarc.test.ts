// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { fillDash, RING_CIRCUMFERENCE } from "./ringarc";

const C = Math.round(RING_CIRCUMFERENCE * 100) / 100;

describe("the fill arc", () => {
  it("draws the share of the ring it is given", () => {
    expect(fillDash(0.5)).toBe(
      `${Math.round((RING_CIRCUMFERENCE / 2) * 100) / 100} ${C}`,
    );
  });

  it("holds a share outside 0 to 1 to the ring", () => {
    expect(fillDash(-0.2)).toBe(`0 ${C}`);
    expect(fillDash(1.4)).toBe(`${C} ${C}`);
  });
});
