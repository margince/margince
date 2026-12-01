// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/**
 * Calls `loaded` each time the document finishes loading web font faces, and
 * returns what stops it. A face first drawn after mount, such as a bold weight,
 * lands after `document.fonts.ready` has settled, so a one-time wait misses it.
 * Only `loadingdone`: a face that fails leaves the fallback already drawn.
 */
export function onFontsLoaded(loaded: () => void): () => void {
  // jsdom and happy-dom have no font set; a stand-in may have no listeners.
  const fonts = globalThis.document?.fonts;
  if (!fonts?.addEventListener) {
    return () => undefined;
  }
  fonts.addEventListener("loadingdone", loaded);
  return () => fonts.removeEventListener("loadingdone", loaded);
}
