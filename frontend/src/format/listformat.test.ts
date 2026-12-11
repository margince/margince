// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { listMoney } from "./listformat";

describe("an amount in a list", () => {
  it("is whole units from one unit up", () => {
    expect(listMoney(1_234_567, "EUR", "en")).toBe("€12,346");
    expect(listMoney(100, "EUR", "en")).toBe("€1");
    expect(listMoney(1_500, "KWD", "en")).toBe("KWD\u00a02");
  });

  it("keeps its minor digits under one unit, so it never reads as zero", () => {
    expect(listMoney(35, "EUR", "en")).toBe("€0.35");
    expect(listMoney(-35, "EUR", "en")).toBe("-€0.35");
    expect(listMoney(350, "KWD", "en")).toBe("KWD\u00a00.350");
  });

  it("is zero only for zero, and the dash with no amount or currency", () => {
    expect(listMoney(0, "EUR", "en")).toBe("€0");
    expect(listMoney(null, "EUR", "en")).toBe("—");
    expect(listMoney(35, null, "en")).toBe("—");
  });
});
