// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { RefObject } from "react";
import { onFontsLoaded } from "./fontsloaded";

/** An element's size as a `useSyncExternalStore` subscription, silent where unmeasurable. */
export function watchSize(element: RefObject<HTMLElement | null>) {
  return (changed: () => void) => {
    const node = element.current;
    if (!node || typeof ResizeObserver === "undefined") {
      return () => undefined;
    }
    const observer = new ResizeObserver(changed);
    observer.observe(node);
    // A late web font changes what sits inside without resizing the box.
    const stopFonts = onFontsLoaded(changed);
    return () => {
      stopFonts();
      observer.disconnect();
    };
  };
}
