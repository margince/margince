/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { afterEach, describe, expect, it, vi } from "vitest";
import { stubFontSet } from "./fontsloaded-testing";
import { watchSize } from "./watchsize";

afterEach(() => {
  vi.unstubAllGlobals();
});

// The box's own resizes are the browser's; only their wiring matters here.
function stubResizes() {
  const wiring = { observed: [] as Element[], disconnected: 0 };
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe(target: Element) {
        wiring.observed.push(target);
      }
      disconnect() {
        wiring.disconnected += 1;
      }
    },
  );
  return wiring;
}

describe("watchSize", () => {
  it("reports a web font landing inside the box", () => {
    const wiring = stubResizes();
    const { land } = stubFontSet();
    const changed = vi.fn();
    const box = document.createElement("div");
    watchSize({ current: box })(changed);

    land();

    expect(changed).toHaveBeenCalledTimes(1);
    expect(wiring.observed).toEqual([box]);
  });

  it("reports nothing once unsubscribed and a font lands", () => {
    const wiring = stubResizes();
    const { land } = stubFontSet();
    const changed = vi.fn();
    const unsubscribe = watchSize({ current: document.createElement("div") })(
      changed,
    );

    unsubscribe();
    land();

    expect(changed).not.toHaveBeenCalled();
    expect(wiring.disconnected).toBe(1);
  });
});
