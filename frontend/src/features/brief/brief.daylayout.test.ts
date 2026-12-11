/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  FACES,
  type FaceWidths,
  placePills,
  usePillWidths,
} from "./brief.daylayout";

const fonts = vi.hoisted(() => {
  const holder: { loaded?: () => void } = {};
  return holder;
});
vi.mock("../../design-system/fontsloaded", () => ({
  onFontsLoaded: (loaded: () => void) => {
    fonts.loaded = loaded;
    return () => undefined;
  },
}));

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

describe("usePillWidths", () => {
  // happy-dom lays nothing out, so every face is given the width set here.
  let drawn = 100;
  beforeEach(() => {
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(
      () => new DOMRect(0, 0, drawn, 20),
    );
  });
  afterEach(() => {
    vi.restoreAllMocks();
  });

  function lineOfOnePill(): HTMLElement {
    const track = document.createElement("div");
    for (const face of FACES) {
      const pill = document.createElement("span");
      pill.dataset.face = face;
      pill.dataset.meeting = "m-1";
      track.append(pill);
    }
    return track;
  }

  it("measures again when a meeting's name changes", () => {
    const track = lineOfOnePill();
    drawn = 100;
    const { result, rerender } = renderHook(
      ({ key }) => usePillWidths(track, key),
      { initialProps: { key: "m-1:Intro" } },
    );
    expect(result.current?.widths.get("m-1")?.named).toBe(100);

    drawn = 180;
    rerender({ key: "m-1:Intro with Acme" });
    expect(result.current?.widths.get("m-1")?.named).toBe(180);
  });

  it("measures again once a web font loads", () => {
    const track = lineOfOnePill();
    drawn = 100;
    const { result } = renderHook(() => usePillWidths(track, "m-1:Intro"));
    expect(result.current?.widths.get("m-1")?.named).toBe(100);

    drawn = 120;
    act(() => fonts.loaded?.());
    expect(result.current?.widths.get("m-1")?.named).toBe(120);
  });
});
