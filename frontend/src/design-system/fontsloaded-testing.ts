// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { onTestFinished } from "vitest";

/** A font set that counts its listeners, so a test sees one left behind. */
class FontSetStandIn extends EventTarget {
  listeners = 0;

  override addEventListener(
    ...args: Parameters<EventTarget["addEventListener"]>
  ) {
    this.listeners += 1;
    super.addEventListener(...args);
  }

  override removeEventListener(
    ...args: Parameters<EventTarget["removeEventListener"]>
  ) {
    this.listeners -= 1;
    super.removeEventListener(...args);
  }
}

/**
 * Puts a font set on the document for this test, standing in for the browser's
 * font loading. `land` lands a face; `listening` counts who still hears one.
 */
export function stubFontSet() {
  const fonts = new FontSetStandIn();
  Object.defineProperty(document, "fonts", {
    configurable: true,
    value: fonts,
  });
  onTestFinished(() => {
    Reflect.deleteProperty(document, "fonts");
  });
  return {
    land: () => fonts.dispatchEvent(new Event("loadingdone")),
    listening: () => fonts.listeners,
  };
}
