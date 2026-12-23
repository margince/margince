// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useRef } from "react";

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
export function focusQueue(): void {
  const place =
    document.querySelector<HTMLElement>(
      '.scheduledsends-view li[data-send][tabindex="0"]',
    ) ??
    document.querySelector<HTMLElement>(
      '.scheduledsends-tabs button[aria-pressed="true"]',
    );
  place?.focus();
}

/** Puts dropped focus back once a move ends: under another day, a row is a new node.
 *  `running` is the moving message's id, or any other name for a bulk move. */
export function useFocusAfterMove(running: string | undefined): void {
  // A move already running at mount began on an earlier visit: not followed.
  const seen = useRef(running);
  const followed = useRef<string | undefined>(undefined);
  useEffect(() => {
    const started = running !== seen.current;
    seen.current = running;
    if (running === undefined) {
      const id = followed.current;
      followed.current = undefined;
      if (id === undefined || !focusDropped()) return;
      const trigger = rescheduleTriggerOf(id);
      if (trigger) trigger.focus();
      else focusQueue();
      return;
    }
    if (started) followed.current = running;
    // Not every browser focuses what a pointer presses, so a press elsewhere
    // also says the reader has moved on.
    const moveOn = ({ target }: PointerEvent) => {
      if (target instanceof Node && rowOf(running)?.contains(target)) return;
      followed.current = undefined;
    };
    document.addEventListener("pointerdown", moveOn);
    return () => document.removeEventListener("pointerdown", moveOn);
  }, [running]);
}
