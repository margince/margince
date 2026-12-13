/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { act, cleanup, render } from "@testing-library/react";
import { createElement } from "react";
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
  const past = (x: number) => ({ x, widths: PILL, past: true });
  const ahead = (x: number) => ({ x, widths: PILL, past: false });

  it("draws a name whole where it fits, opening toward the line's end", () => {
    expect(placePills([ahead(100)], 1000)).toEqual([
      { face: "named", opensLeft: false, pull: 0, lane: 0, folded: false },
    ]);
  });

  it("opens leftward near the line's end, so the pill stays inside", () => {
    expect(placePills([ahead(900)], 1000)).toEqual([
      { face: "named", opensLeft: true, pull: 0, lane: 0, folded: false },
    ]);
  });

  it("slides a meeting still to come back from the end rather than drop its name", () => {
    expect(placePills([ahead(150)], 320)).toEqual([
      { face: "named", opensLeft: false, pull: 130, lane: 0, folded: false },
    ]);
  });

  it("drops a past meeting's name, then its badge, before it passes either end", () => {
    expect(placePills([past(150)], 300)).toMatchObject([{ face: "timed" }]);
    expect(placePills([past(100)], 200)).toMatchObject([{ face: "bare" }]);
  });

  it("drops a name to its time only where the name is longer than the line", () => {
    expect(placePills([ahead(100)], 200)).toMatchObject([{ face: "bare" }]);
  });

  it("takes only the rows its pills need", () => {
    const slots = placePills([ahead(0), ahead(100), ahead(700)], 1200);
    expect(slots.map(({ lane }) => lane)).toEqual([0, 1, 0]);
  });

  it("gives past meetings the richest face a row still has room for, latest first", () => {
    const slots = placePills(
      [past(0), past(100), past(200), ahead(600)],
      1200,
      2,
    );
    expect(slots.map(({ face }) => face)).toEqual([
      "timed",
      "named",
      "named",
      "named",
    ]);
    expect(slots.some(({ folded }) => folded)).toBe(false);
  });

  it("folds the meetings past the last row it may take", () => {
    const slots = placePills(
      [ahead(0), ahead(50), ahead(100), ahead(150)],
      1200,
      3,
    );
    expect(slots.map(({ folded }) => folded)).toEqual([
      false,
      false,
      false,
      true,
    ]);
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
    cleanup();
    vi.restoreAllMocks();
  });

  type Measured = ReturnType<typeof usePillWidths>["sized"];

  type LineProps = Readonly<{ title: string; seen: (sized: Measured) => void }>;

  /** A line of one meeting's three faces, as the day line draws it unmeasured. */
  function Line({ title, seen }: LineProps) {
    const { trackRef, sized } = usePillWidths(`m-1:${title}`);
    seen(sized);
    return createElement(
      "div",
      { ref: trackRef },
      FACES.map((face) =>
        createElement("span", {
          key: face,
          "data-face": face,
          "data-meeting": "m-1",
        }),
      ),
    );
  }

  // One component type across rerenders, so a new title updates the hook in
  // place instead of mounting a fresh one.
  const lineOfOnePill = (title: string, seen: LineProps["seen"]) =>
    createElement(Line, { title, seen });

  it("measures again when a meeting's name changes", () => {
    const seen: { last: Measured } = { last: null };
    const see = (sized: Measured) => {
      seen.last = sized;
    };
    drawn = 100;
    const { rerender } = render(lineOfOnePill("Intro", see));
    expect(seen.last?.widths.get("m-1")?.named).toBe(100);

    drawn = 180;
    rerender(lineOfOnePill("Intro with Acme", see));
    expect(seen.last?.widths.get("m-1")?.named).toBe(180);
  });

  it("measures again once a web font loads", () => {
    const seen: { last: Measured } = { last: null };
    drawn = 100;
    render(
      lineOfOnePill("Intro", (sized) => {
        seen.last = sized;
      }),
    );
    expect(seen.last?.widths.get("m-1")?.named).toBe(100);

    drawn = 120;
    act(() => fonts.loaded?.());
    expect(seen.last?.widths.get("m-1")?.named).toBe(120);
  });
});
