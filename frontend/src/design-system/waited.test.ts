/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { act, renderHook } from "@testing-library/react";
import { useLayoutEffect } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useWaited } from "./waited";

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
});

// Every answer that reached the page, in order.
function watched(delayMs: number | undefined) {
  const drawn: boolean[] = [];
  const hook = renderHook(
    ({ delay }: { delay: number | undefined }) => {
      const waited = useWaited(delay);
      useLayoutEffect(() => {
        drawn.push(waited);
      });
    },
    { initialProps: { delay: delayMs } },
  );
  const wait = (delay: number | undefined) => hook.rerender({ delay });
  return { drawn, wait };
}

const pass = (ms: number) => {
  act(() => {
    vi.advanceTimersByTime(ms);
  });
};

describe("useWaited", () => {
  it("has waited already without a delay", () => {
    expect(watched(undefined).drawn).toEqual([true]);
  });

  it("turns true once the delay has passed", () => {
    const { drawn } = watched(200);
    pass(199);
    expect(drawn).toEqual([false]);
    pass(1);
    expect(drawn).toEqual([false, true]);
  });

  it("starts over on a new delay, and never draws the old answer for it", () => {
    const { drawn, wait } = watched(200);
    pass(200);
    drawn.length = 0;
    wait(300);
    expect(drawn).toEqual([false]);
    pass(300);
    expect(drawn).toEqual([false, true]);
  });

  it("has waited at once when the delay is dropped", () => {
    const { drawn, wait } = watched(200);
    drawn.length = 0;
    wait(undefined);
    expect(drawn).toEqual([true]);
  });
});
