/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  inViewShift,
  restingShift,
  useClippedEdges,
  useScrollRegion,
} from "./scrollregion";

type Watch = Readonly<{ nodes: Set<Element>; resized: () => void }>;
let watches: Set<Watch> = new Set();

beforeEach(() => {
  watches = new Set();
  vi.stubGlobal(
    "ResizeObserver",
    class {
      private readonly watch: Watch;
      constructor(resized: () => void) {
        this.watch = { nodes: new Set(), resized };
        watches.add(this.watch);
      }
      observe(node: Element) {
        this.watch.nodes.add(node);
      }
      disconnect() {
        watches.delete(this.watch);
      }
    },
  );
});
afterEach(() => {
  vi.unstubAllGlobals();
  document.body.replaceChildren();
});

function boxOf(scrollWidth: number) {
  const box = document.createElement("div");
  box.append(document.createElement("table"));
  widen(box, scrollWidth);
  return box;
}

function widen(box: HTMLElement, scrollWidth: number) {
  Object.defineProperties(box, {
    clientWidth: { value: 300, configurable: true },
    scrollWidth: { value: scrollWidth, configurable: true },
  });
}

function resize(node: Element) {
  act(() => {
    for (const watch of [...watches]) {
      if (watch.nodes.has(node)) {
        watch.resized();
      }
    }
  });
}

const STOP = { tabIndex: 0, role: "region", "aria-label": "Deals" };

describe("useScrollRegion", () => {
  it("is a named stop only while the box holds more than it shows", () => {
    const box = { current: boxOf(300) };
    const { result } = renderHook(() => useScrollRegion(box, "Deals"));
    expect(result.current).toEqual({});
    widen(box.current, 900);
    resize(box.current.children[0] ?? box.current);
    expect(result.current).toEqual(STOP);
    widen(box.current, 300);
    resize(box.current);
    expect(result.current).toEqual({});
  });

  it("watches the box that took the place of the first one", () => {
    const first = boxOf(300);
    const box = { current: first };
    const { result, rerender } = renderHook(() =>
      useScrollRegion(box, "Deals"),
    );
    const second = boxOf(300);
    box.current = second;
    rerender();
    widen(second, 900);
    resize(second);
    expect(result.current).toEqual(STOP);
    expect([...watches].some((watch) => watch.nodes.has(first))).toBe(false);
  });
});

// A strip 300px wide that starts 100px in, with 32px of fade at each end: the
// room between the fades runs from 132 to 368.
function stripOf(direction: "ltr" | "rtl" = "ltr") {
  const strip = boxOf(900);
  strip.style.direction = direction;
  strip.style.setProperty("scroll-padding-inline-start", "32px");
  strip.getBoundingClientRect = () => new DOMRect(100, 0, 300, 36);
  document.body.append(strip);
  return strip;
}

const item = (left: number, width: number) => new DOMRect(left, 0, width, 36);

describe("inViewShift", () => {
  it("leaves an item that stands clear of both fades where it is", () => {
    expect(inViewShift(item(132, 80), stripOf())).toBe(0);
    expect(inViewShift(item(288, 80), stripOf())).toBe(0);
  });

  it("brings an item out from under either fade, and no further", () => {
    expect(inViewShift(item(110, 80), stripOf())).toBe(-22);
    expect(inViewShift(item(313, 80), stripOf())).toBe(25);
    expect(inViewShift(item(500, 80), stripOf())).toBe(212);
  });

  it("measures the same in a right-to-left strip", () => {
    expect(inViewShift(item(110, 80), stripOf("rtl"))).toBe(-22);
    expect(inViewShift(item(313, 80), stripOf("rtl"))).toBe(25);
  });

  it("starts an item wider than the room just past the start fade", () => {
    expect(inViewShift(item(200, 260), stripOf())).toBe(68);
    // Its start is its right edge, which lands on 368.
    expect(inViewShift(item(200, 260), stripOf("rtl"))).toBe(92);
  });

  it("counts no fade on a strip that holds no room for one", () => {
    const strip = stripOf();
    strip.style.removeProperty("scroll-padding-inline-start");
    expect(inViewShift(item(100, 80), strip)).toBe(0);
    expect(inViewShift(item(90, 80), strip)).toBe(-10);
  });
});

describe("restingShift", () => {
  it("centres an item that fits between the fades", () => {
    expect(restingShift(item(132, 80), stripOf())).toBe(-78);
    expect(restingShift(item(210, 80), stripOf())).toBe(0);
  });
});

describe("useClippedEdges", () => {
  // `byKeyboard` is the browser's answer to :focus-visible, which happy-dom
  // cannot tell from how the focus came.
  function pillUnderTheEndFade(strip: HTMLElement, byKeyboard: boolean) {
    const pill = document.createElement("button");
    pill.getBoundingClientRect = () => item(313 - strip.scrollLeft, 80);
    vi.spyOn(pill, "matches").mockReturnValue(byKeyboard);
    strip.append(pill);
    return pill;
  }

  it("scrolls an item the keyboard reaches clear of the fade", () => {
    const strip = stripOf();
    const box = { current: strip };
    const pill = pillUnderTheEndFade(strip, true);
    const { result } = renderHook(() => useClippedEdges(box));
    expect(result.current).toEqual({ start: false, end: true });
    act(() => pill.focus());
    expect(strip.scrollLeft).toBe(25);
    expect(pill.getBoundingClientRect().right).toBe(368);
  });

  it("leaves an item in place under a pointer press", () => {
    const strip = stripOf();
    const box = { current: strip };
    const pill = pillUnderTheEndFade(strip, false);
    renderHook(() => useClippedEdges(box));
    act(() => pill.focus());
    expect(document.activeElement).toBe(pill);
    expect(strip.scrollLeft).toBe(0);
  });

  it("stays put when the strip itself takes the focus", () => {
    const strip = stripOf();
    const box = { current: strip };
    strip.tabIndex = 0;
    renderHook(() => useClippedEdges(box));
    act(() => strip.focus());
    expect(document.activeElement).toBe(strip);
    expect(strip.scrollLeft).toBe(0);
  });

  it("follows the strip no more once its owner is gone", () => {
    const strip = stripOf();
    const box = { current: strip };
    const pill = pillUnderTheEndFade(strip, true);
    const { unmount } = renderHook(() => useClippedEdges(box));
    expect(watches.size).toBe(1);
    unmount();
    act(() => pill.focus());
    expect(strip.scrollLeft).toBe(0);
    expect(watches.size).toBe(0);
  });
});
