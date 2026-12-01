/** @vitest-environment jsdom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { afterEach, describe, expect, it, vi } from "vitest";
import { onFontsLoaded } from "./fontsloaded";
import { stubFontSet } from "./fontsloaded-testing";

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("onFontsLoaded", () => {
  it("calls back each time a face lands", () => {
    const { land } = stubFontSet();
    const loaded = vi.fn();
    onFontsLoaded(loaded);

    land();
    land();

    expect(loaded).toHaveBeenCalledTimes(2);
  });

  it("calls back no more once stopped", () => {
    const { land } = stubFontSet();
    const loaded = vi.fn();
    const stop = onFontsLoaded(loaded);

    stop();
    land();

    expect(loaded).not.toHaveBeenCalled();
  });

  it("ignores a face that fails to load", () => {
    stubFontSet();
    const loaded = vi.fn();
    onFontsLoaded(loaded);

    document.fonts.dispatchEvent(new Event("loadingerror"));

    expect(loaded).not.toHaveBeenCalled();
  });

  it("does nothing on a document with no font set", () => {
    const stop = onFontsLoaded(vi.fn());

    expect(stop()).toBeUndefined();
  });

  it("does nothing on a font set that cannot be listened to", () => {
    Object.defineProperty(document, "fonts", { configurable: true, value: {} });
    const stop = onFontsLoaded(vi.fn());
    Reflect.deleteProperty(document, "fonts");

    expect(stop()).toBeUndefined();
  });

  it("does nothing with no document at all", () => {
    vi.stubGlobal("document", undefined);
    const stop = onFontsLoaded(vi.fn());

    expect(stop()).toBeUndefined();
  });
});
