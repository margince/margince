/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useScrollRegion } from "./scrollregion";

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
