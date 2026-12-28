// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type MouseEvent,
  type RefObject,
  useCallback,
  useEffect,
  useRef,
} from "react";

/** Where focus sat in a message: one of its two controls, or its own body. */
export type ToastControl = "act" | "close" | "body";

export function focusedControl(output: HTMLElement): ToastControl | null {
  const active = document.activeElement;
  if (!(active instanceof HTMLElement) || !output.contains(active)) {
    return null;
  }
  const control = active.dataset.toastControl;
  return control === "act" || control === "close" ? control : "body";
}

/** The control matching `control` in the region, else its first focusable. */
export function refocusTarget(region: HTMLElement, control: ToastControl) {
  const same =
    control === "body"
      ? null
      : region.querySelector<HTMLElement>(`[data-toast-control="${control}"]`);
  return same ?? region.querySelector<HTMLElement>("a[href], button");
}

// The last place focus sat outside every toast. Read at the press, not at
// `show`: a write's own row may hand focus on after the message is shown.
export function useLeftFrom(): RefObject<HTMLElement | null> {
  const leftFrom = useRef<HTMLElement | null>(null);
  useEffect(() => {
    const outside = (node: EventTarget | null) =>
      node instanceof HTMLElement && node.closest(".toast-region") === null;
    const entered = (event: FocusEvent) => {
      if (outside(event.target) && event.target instanceof HTMLElement) {
        leftFrom.current = event.target;
      }
    };
    const dropped = (event: FocusEvent) => {
      if (outside(event.target) && event.relatedTarget === null) {
        leftFrom.current = null;
      }
    };
    document.addEventListener("focusin", entered);
    document.addEventListener("focusout", dropped);
    return () => {
      document.removeEventListener("focusin", entered);
      document.removeEventListener("focusout", dropped);
    };
  }, []);
  return leftFrom;
}

// After the action's own effects commit, and only if nothing else took focus:
// an action that navigates or focuses its result keeps what it did.
export function useHandBack(): (
  back: HTMLElement,
  options: FocusOptions,
) => void {
  const frame = useRef<number | null>(null);
  useEffect(
    () => () => {
      if (frame.current !== null) {
        cancelAnimationFrame(frame.current);
      }
    },
    [],
  );
  return useCallback((back: HTMLElement, options: FocusOptions) => {
    if (frame.current !== null) {
      cancelAnimationFrame(frame.current);
    }
    frame.current = requestAnimationFrame(() => {
      frame.current = null;
      const at = document.activeElement;
      const unclaimed =
        at === null ||
        at === document.body ||
        at.closest(".toast-region") !== null;
      if (unclaimed && back.isConnected) {
        back.focus(options);
      }
    });
  }, []);
}

// A click made by Enter or Space counts no presses.
export function pointerPressed(event: Pick<MouseEvent, "detail">): boolean {
  return event.detail > 0;
}
