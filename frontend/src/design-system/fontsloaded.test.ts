/** @vitest-environment jsdom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { afterEach, describe, expect, it, vi } from "vitest";
import { onFontsLoaded } from "./fontsloaded";
import { FontSetStandIn, stubFontSet } from "./fontsloaded-testing";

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

describe("the font set stand-in", () => {
  it("counts a callback added twice as one listener", () => {
    const fonts = new FontSetStandIn();
    const heard = () => undefined;
    fonts.addEventListener("loadingdone", heard);
    fonts.addEventListener("loadingdone", heard);

    expect(fonts.listeners()).toBe(1);
  });

  it("keeps a capture listener a bubbling removal does not match", () => {
    const fonts = new FontSetStandIn();
    const heard = () => undefined;
    fonts.addEventListener("loadingdone", heard, true);

    fonts.removeEventListener("loadingdone", heard, { capture: false });
    expect(fonts.listeners()).toBe(1);

    fonts.removeEventListener("loadingdone", heard, { capture: true });
    expect(fonts.listeners()).toBe(0);
  });

  it("counts no null callback and no removal of one never added", () => {
    const fonts = new FontSetStandIn();
    fonts.addEventListener("loadingdone", null);
    fonts.removeEventListener("loadingdone", null);
    fonts.removeEventListener("loadingdone", () => undefined);

    expect(fonts.listeners()).toBe(0);
  });

  it("refuses a listener that EventTarget would remove on its own", () => {
    const fonts = new FontSetStandIn();
    const heard = () => undefined;

    expect(() =>
      fonts.addEventListener("loadingdone", heard, { once: true }),
    ).toThrow(/once or signal/);
    expect(() =>
      fonts.addEventListener("loadingdone", heard, {
        signal: new AbortController().signal,
      }),
    ).toThrow(/once or signal/);
  });
});
