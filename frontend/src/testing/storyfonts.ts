// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Under the 30 s a capture allows a story, so a slow face is still named.
export const FONT_WAIT_MS = 10_000;

/**
 * Loads every face the page declares, so no story measures a fallback font.
 * A face that fails or takes too long is reported, and the story still renders.
 */
export async function loadStoryFonts(): Promise<void> {
  // Not `document.fonts.ready`: it settles while no face has been asked for.
  const faces = [...document.fonts];
  let timer: ReturnType<typeof setTimeout> | undefined;
  await Promise.race([
    Promise.allSettled(faces.map((face) => face.load())),
    new Promise((resolve) => {
      timer = setTimeout(resolve, FONT_WAIT_MS);
    }),
  ]);
  clearTimeout(timer);
  const missing = faces.filter((face) => face.status !== "loaded");
  if (missing.length > 0) {
    const names = new Set(
      missing.map(({ family, weight }) => `${family} ${weight}`),
    );
    console.error(
      `the story renders with a fallback font; not loaded: ${[...names].join(", ")}`,
    );
  }
}
