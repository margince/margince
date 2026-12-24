// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useState } from "react";

/**
 * Whether a wait has lasted `delayMs`, so a pending state can stay hidden
 * through a wait too short to be worth showing. Unset, it has waited already.
 */
export function useWaited(delayMs: number | undefined): boolean {
  const [waited, setWaited] = useState(false);
  const [timed, setTimed] = useState(delayMs);
  if (delayMs !== timed) {
    setTimed(delayMs);
    setWaited(false);
  }
  useEffect(() => {
    if (delayMs === undefined) {
      return;
    }
    // The clock runs per mount and per delay, not per read. A reader typing
    // through a slow search sees one bar, not one that blinks on every key.
    const timer = setTimeout(() => setWaited(true), delayMs);
    return () => clearTimeout(timer);
  }, [delayMs]);
  return delayMs === undefined || waited;
}

/** Whether `waiting` has held for `delayMs` without a break. */
export function useWaitedWhile(waiting: boolean, delayMs: number): boolean {
  const [waited, setWaited] = useState(false);
  // Reset in render, not in an effect, so the next wait has no frame of a stale true.
  if (!waiting && waited) {
    setWaited(false);
  }
  useEffect(() => {
    if (!waiting) return;
    const timer = setTimeout(() => setWaited(true), delayMs);
    return () => clearTimeout(timer);
  }, [waiting, delayMs]);
  return waiting && waited;
}
