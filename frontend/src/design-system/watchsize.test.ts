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
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      disconnect() {}
    },
  );
}

describe("watchSize", () => {
  it("reports a web font landing inside the box", () => {
    stubResizes();
    const { land } = stubFontSet();
    const changed = vi.fn();
    watchSize({ current: document.createElement("div") })(changed);

    land();

    expect(changed).toHaveBeenCalledTimes(1);
  });

  it("reports nothing once unsubscribed and a font lands", () => {
    stubResizes();
    const { land } = stubFontSet();
    const changed = vi.fn();
    const unsubscribe = watchSize({ current: document.createElement("div") })(
      changed,
    );

    unsubscribe();
    land();

    expect(changed).not.toHaveBeenCalled();
  });
});
