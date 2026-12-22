// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { sizeBandRange } from "./sizeband";

describe("sizeBandRange", () => {
  it("joins the grouped figures with a hyphen, as a range of figures is written", () => {
    const wire = ["1-10", "501-1000", "1001-5000", "5000+"];
    expect(wire.map((band) => sizeBandRange(band, "en"))).toEqual([
      "1-10",
      "501-1,000",
      "1,001-5,000",
      "5,000+",
    ]);
  });

  it("groups each figure the reader's way", () => {
    expect(sizeBandRange("1001-5000", "de")).toBe("1.001-5.000");
    expect(sizeBandRange("5000+", "vi")).toBe("5.000+");
  });
});
