// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { onTestFinished } from "vitest";

/**
 * Puts a font set on the document for this test, standing in for the browser's
 * font loading. The returned call lands a face.
 */
export function stubFontSet(): () => void {
  const fonts = new EventTarget();
  Object.defineProperty(document, "fonts", {
    configurable: true,
    value: fonts,
  });
  onTestFinished(() => {
    Reflect.deleteProperty(document, "fonts");
  });
  return () => fonts.dispatchEvent(new Event("loadingdone"));
}
