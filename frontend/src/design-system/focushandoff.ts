// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type RefObject, useLayoutEffect, useRef } from "react";

/** Whether the control that held focus left the page and nothing took it since. */
export function focusDropped(): boolean {
  const active = document.activeElement;
  return !active?.isConnected || active === document.body;
}

// A write that runs at once can unmount its own control and drop focus to
// <body>. The landing is read at unmount, so a re-render never moves focus.
// React takes a control out before it puts new siblings in, so a landing the
// same commit draws needs `afterCommit`.
export function useFocusHandoff(
  source: RefObject<HTMLElement | null>,
  landing: () => HTMLElement | null,
  {
    preventScroll = false,
    afterCommit = false,
  }: Readonly<{ preventScroll?: boolean; afterCommit?: boolean }> = {},
): void {
  const latest = useRef({ landing, preventScroll, afterCommit });
  // Copied each commit: the source's ref may already be detached at unmount.
  const held = useRef<HTMLElement | null>(null);
  useLayoutEffect(() => {
    latest.current = { landing, preventScroll, afterCommit };
    held.current = source.current;
  });
  // StrictMode unmounts a new component and mounts it again in one go. A source
  // that is back before the next microtask never left, so it keeps its focus.
  const handedFrom = useRef<HTMLElement | null>(null);
  useLayoutEffect(() => {
    handedFrom.current?.focus({ preventScroll: true });
    return () => {
      const active = document.activeElement;
      if (!(active instanceof HTMLElement) || !held.current?.contains(active)) {
        return;
      }
      handedFrom.current = active;
      const {
        landing: land,
        preventScroll: still,
        afterCommit: later,
      } = latest.current;
      queueMicrotask(() => {
        handedFrom.current = null;
        if (later && focusDropped()) {
          land()?.focus({ preventScroll: still });
        }
      });
      if (!later) {
        land()?.focus({ preventScroll: still });
      }
    };
  }, []);
}
