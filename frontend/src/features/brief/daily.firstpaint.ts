// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useState } from "react";

/**
 * Whether the browser has had a quiet moment after the first paint. The blocks
 * that wait on it start their own reads then, so they never compete with the
 * paint the screen is measured on.
 */
export function useAfterFirstPaint(painted: boolean): boolean {
  const [idle, setIdle] = useState(false);
  useEffect(() => {
    if (!painted) return;
    const run = () => setIdle(true);
    if (typeof requestIdleCallback === "function") {
      const id = requestIdleCallback(run, { timeout: 2_000 });
      return () => cancelIdleCallback(id);
    }
    const id = setTimeout(run, 0);
    return () => clearTimeout(id);
  }, [painted]);
  return idle;
}
