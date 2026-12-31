// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type FocusEvent, useCallback, useEffect, useRef } from "react";
import { focusDropped } from "../../design-system/focushandoff";

const ROWS = ".co-task-group [data-key]";

type Held = Readonly<{ element: Element; at: number }>;

/**
 * Keeps the keyboard's place in a list whose rows leave: when the row that
 * held focus goes, the row now in its place takes it, or the list itself.
 */
export function useRowFocus() {
  const list = useRef<HTMLDivElement>(null);
  const held = useRef<Held | null>(null);
  const onFocus = useCallback((event: FocusEvent<HTMLElement>) => {
    const row = event.target.closest(ROWS);
    // A verb outside the rows can leave too, as the empty list's Add task does.
    held.current = {
      element: row ?? event.target,
      at: row ? rowsIn(list.current).indexOf(row) : 0,
    };
  }, []);
  useEffect(() => {
    const was = held.current;
    if (!was || was.element.isConnected) return;
    held.current = null;
    if (!focusDropped()) return;
    const rows = rowsIn(list.current);
    const next = rows[Math.min(was.at, rows.length - 1)];
    const way = next?.querySelector<HTMLElement>(".work-row-way");
    (way ?? list.current)?.focus({ preventScroll: true });
  });
  return { list, onFocus };
}

const rowsIn = (list: Element | null): Element[] => [
  ...(list?.querySelectorAll(ROWS) ?? []),
];
