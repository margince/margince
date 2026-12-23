// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type RefObject, useEffect, useRef } from "react";
import { pointerPressed } from "../../design-system/toastfocus";

export function rowOf(id: string): HTMLElement | null {
  return document.querySelector<HTMLElement>(`li[data-send="${id}"]`);
}

// Popover takes no data attribute for its trigger, so its label carries one.
export function rescheduleTriggerOf(id: string): HTMLButtonElement | null {
  return (
    rowOf(id)?.querySelector("[data-reschedule-label]")?.closest("button") ??
    null
  );
}

/** Whether the control that held focus left the page and nothing took it since. */
export function focusDropped(): boolean {
  const active = document.activeElement;
  return !active?.isConnected || active === document.body;
}

/** The row in the tab order, or the selected tab when the tab has no row. */
export function queueStop(): HTMLElement | null {
  return (
    document.querySelector<HTMLElement>(
      '.scheduledsends-view li[data-send][tabindex="0"]',
    ) ??
    document.querySelector<HTMLElement>(
      '.scheduledsends-tabs button[aria-pressed="true"]',
    )
  );
}

/** Whether the reader last acted by pointer rather than by key. Focus handed back
 *  after a pointer press leaves the page where the reader scrolled it. */
export function useLastActByPointer(): RefObject<boolean> {
  const byPointer = useRef(false);
  useEffect(() => {
    const clicked = (event: MouseEvent) => {
      byPointer.current = pointerPressed(event);
    };
    const keyed = () => {
      byPointer.current = false;
    };
    document.addEventListener("click", clicked, true);
    document.addEventListener("keydown", keyed, true);
    return () => {
      document.removeEventListener("click", clicked, true);
      document.removeEventListener("keydown", keyed, true);
    };
  }, []);
  return byPointer;
}

// A message's id, or the mutation's own number for a bulk run.
type Run = string | number;

const isIn = (id: Run, target: EventTarget | null) =>
  typeof id === "string" &&
  target instanceof Node &&
  rowOf(id)?.contains(target) === true;

function land(run: Run, options: FocusOptions): void {
  if (!focusDropped()) return;
  const trigger = typeof run === "string" ? rescheduleTriggerOf(run) : null;
  (trigger ?? queueStop())?.focus(options);
}

/** Puts dropped focus back as each move ends: under another day, a row is a new node. */
export function useFocusAfterMove(
  movingIds: readonly (string | undefined)[],
  bulkRunIds: readonly number[],
): void {
  // A move already running at mount began on an earlier visit: not followed.
  const seen = useRef<readonly Run[] | null>(null);
  const followed = useRef(new Map<Run, FocusOptions>());
  const byPointer = useLastActByPointer();

  useEffect(() => {
    const running: Run[] = [
      ...movingIds.filter((id) => id !== undefined),
      ...bulkRunIds,
    ];
    const before = seen.current ?? running;
    seen.current = running;
    for (const run of running.filter((each) => !before.includes(each))) {
      followed.current.set(run, { preventScroll: byPointer.current });
    }
    for (const run of before.filter((each) => !running.includes(each))) {
      const options = followed.current.get(run);
      followed.current.delete(run);
      if (options) land(run, options);
    }
  }, [movingIds, bulkRunIds, byPointer]);

  useEffect(() => {
    // Not every browser focuses what a pointer presses, so a press elsewhere
    // also says the reader has moved on. A toast hands focus back itself.
    const moveOn = ({ target }: PointerEvent) => {
      if (target instanceof Element && target.closest(".toast-region")) return;
      for (const run of followed.current.keys()) {
        if (!isIn(run, target)) followed.current.delete(run);
      }
    };
    document.addEventListener("pointerdown", moveOn);
    return () => document.removeEventListener("pointerdown", moveOn);
  }, []);
}
