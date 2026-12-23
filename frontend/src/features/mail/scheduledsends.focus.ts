// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useRef } from "react";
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

export function rowInTabOrder(): HTMLElement | null {
  return document.querySelector<HTMLElement>(
    '.scheduledsends-view li[data-send][tabindex="0"]',
  );
}

function selectedTab(): HTMLElement | null {
  return document.querySelector<HTMLElement>(
    '.scheduledsends-tabs button[aria-pressed="true"]',
  );
}

// A message's id, or null for a bulk move, which names no one message.
type Run = string | null;

const isIn = (id: Run, target: EventTarget | null) =>
  id !== null && target instanceof Node && rowOf(id)?.contains(target) === true;

function land(run: Run, options: FocusOptions): void {
  if (!focusDropped()) return;
  const trigger = run === null ? null : rescheduleTriggerOf(run);
  (trigger ?? rowInTabOrder() ?? selectedTab())?.focus(options);
}

/** Puts dropped focus back as each move ends: under another day, a row is a new
 *  node. A move the pointer started leaves the page where the reader scrolled it. */
export function useFocusAfterMove(
  movingIds: readonly (string | undefined)[],
  bulkMoving: boolean,
): void {
  // A move already running at mount began on an earlier visit: not followed.
  const seen = useRef<readonly Run[] | null>(null);
  const followed = useRef(new Map<Run, FocusOptions>());
  const byPointer = useRef(false);

  useEffect(() => {
    const running: Run[] = movingIds.filter((id) => id !== undefined);
    if (bulkMoving) running.push(null);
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
  }, [movingIds, bulkMoving]);

  useEffect(() => {
    const pressed = (event: MouseEvent) => {
      byPointer.current = pointerPressed(event);
    };
    // Not every browser focuses what a pointer presses, so a press elsewhere
    // also says the reader has moved on. A toast hands focus back itself.
    const moveOn = ({ target }: PointerEvent) => {
      if (target instanceof Element && target.closest(".toast-region")) return;
      for (const run of followed.current.keys()) {
        if (!isIn(run, target)) followed.current.delete(run);
      }
    };
    document.addEventListener("click", pressed, true);
    document.addEventListener("pointerdown", moveOn);
    return () => {
      document.removeEventListener("click", pressed, true);
      document.removeEventListener("pointerdown", moveOn);
    };
  }, []);
}
