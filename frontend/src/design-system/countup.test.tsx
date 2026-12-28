/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { act, cleanup, render } from "@testing-library/react";
import { Profiler } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { CountUp } from "./countup";

let reduced = false;
let changed: () => void = () => undefined;

function prefer(next: boolean) {
  reduced = next;
  act(() => changed());
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal("matchMedia", () => ({
    get matches() {
      return reduced;
    },
    addEventListener: (_: string, listen: () => void) => {
      changed = listen;
    },
    removeEventListener: () => undefined,
  }));
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

// The numbers that reached the page, in order.
function counting(value: number) {
  const drawn: number[] = [];
  const tree = (next: number) => (
    <Profiler
      id="count"
      onRender={() => {
        const text = document.querySelector(".countup")?.textContent;
        drawn.push(Number(text));
      }}
    >
      <CountUp value={next} locale="en" />
    </Profiler>
  );
  const { rerender } = render(tree(value));
  return { drawn, to: (next: number) => rerender(tree(next)) };
}

const pass = (ms: number) => {
  act(() => {
    vi.advanceTimersByTime(ms);
  });
};

describe("CountUp", () => {
  it("draws each number whole under reduced motion, never the one before", () => {
    reduced = true;
    const { drawn, to } = counting(12);
    to(40);
    expect(drawn).toEqual([12, 40]);
  });

  it("draws a value that is no number without looping", () => {
    reduced = true;
    expect(counting(Number.NaN).drawn).toEqual([Number.NaN]);
  });

  it("keeps the number when the reader allows motion again", () => {
    reduced = true;
    const { drawn, to } = counting(12);
    to(40);
    prefer(false);
    pass(2000);
    expect(drawn.at(-1)).toBe(40);
  });

  it("goes on from the number on screen when a new one lands mid-run", () => {
    reduced = false;
    const { drawn, to } = counting(100);
    pass(300);
    const reached = drawn.at(-1) ?? 0;
    expect(reached).toBeGreaterThan(0);
    expect(reached).toBeLessThan(100);
    drawn.length = 0;
    to(200);
    pass(2000);
    expect(Math.min(...drawn)).toBe(reached);
    expect(drawn.at(-1)).toBe(200);
  });
});
