// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type RefObject, useLayoutEffect, useRef } from "react";

// A write that runs at once can unmount its own control and drop focus to
// <body>. The landing is read at unmount, so a re-render never moves focus.
export function useFocusHandoff(
  source: RefObject<HTMLElement | null>,
  landing: () => HTMLElement | null,
  { preventScroll = false }: Readonly<{ preventScroll?: boolean }> = {},
): void {
  const latest = useRef({ landing, preventScroll });
  // Copied each commit: the source's ref may already be detached at unmount.
  const held = useRef<HTMLElement | null>(null);
  useLayoutEffect(() => {
    latest.current = { landing, preventScroll };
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
      queueMicrotask(() => {
        handedFrom.current = null;
      });
      const { landing: land, preventScroll: still } = latest.current;
      land()?.focus({ preventScroll: still });
    };
  }, []);
}
