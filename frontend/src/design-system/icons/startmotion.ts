// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/**
 * Loads the stylesheet that moves the icons once the page has time for it. An
 * icon draws whole without it, so it never holds up a first paint.
 */
export function startIconMotion(): void {
  const load = () => {
    import("./motion").catch((error: unknown) =>
      console.error("The icons stay still: their motion did not load", error),
    );
  };
  if (typeof requestIdleCallback === "function")
    requestIdleCallback(load, { timeout: 5_000 });
  else setTimeout(load, 1_000);
}
