// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { type FaceWidths, placePills } from "./brief.daylayout";

const PILL: FaceWidths = { named: 300, timed: 140, bare: 60 };

describe("placePills", () => {
  it("draws a name whole where it fits, opening toward the line's end", () => {
    expect(placePills([{ x: 100, widths: PILL }], 1000)).toEqual([
      { face: "named", opensLeft: false, lane: 0 },
    ]);
  });

  it("opens leftward near the line's end, so the pill stays inside", () => {
    expect(placePills([{ x: 900, widths: PILL }], 1000)).toEqual([
      { face: "named", opensLeft: true, lane: 0 },
    ]);
  });

  it("drops the name, then the badge, before a pill passes either end", () => {
    expect(placePills([{ x: 150, widths: PILL }], 300)).toEqual([
      { face: "timed", opensLeft: false, lane: 0 },
    ]);
    expect(placePills([{ x: 100, widths: PILL }], 200)).toEqual([
      { face: "bare", opensLeft: false, lane: 0 },
    ]);
  });

  it("takes only the rows its pills need", () => {
    const slots = placePills(
      [
        { x: 0, widths: PILL },
        { x: 100, widths: PILL },
        { x: 700, widths: PILL },
      ],
      1200,
    );
    expect(slots.map(({ lane }) => lane)).toEqual([0, 1, 0]);
  });
});
