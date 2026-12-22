// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type RefObject, useLayoutEffect, useRef } from "react";
import { usePresence } from "./presence";

// Height cannot move to or from `auto`: the box is held at measured pixels while
// `[data-folding]` moves it. The stylesheet owns the time, curve and reduced motion.

/** The box's border-box height shut and open, measured while it is open. */
export type FoldEnds = (box: HTMLElement) => Readonly<{
  shut: number;
  open: number;
}>;

const FOLDING = "data-folding";

/** Moves `box` between its shut and open heights, and with its content while open.
 * Returns whether the content is on screen: while open and through the close. */
export function useFold(
  box: RefObject<HTMLElement | null>,
  open: boolean,
  ends: FoldEnds,
): boolean {
  const last = useRef(open);
  const run = useRef(0);
  // Declared before `usePresence`, whose effect asks the box what is moving:
  // the transition must exist by then, or the close ends before it starts.
  useLayoutEffect(() => {
    const element = box.current;
    if (last.current === open) {
      return;
    }
    last.current = open;
    run.current += 1;
    if (element === null || !moves(element)) {
      return;
    }
    const at = ends(element);
    moveTo(element, open ? at.shut : at.open, open ? at.open : at.shut);
  }, [box, ends, open]);
  useLayoutEffect(() => {
    const element = box.current;
    if (!open || element === null || !moves(element)) {
      return;
    }
    const token = run.current;
    const stop = follow(element, ends, () => run.current === token);
    return () => {
      run.current += 1;
      stop();
    };
  }, [box, ends, open]);
  const { mounted } = usePresence({ open, element: box });
  useLayoutEffect(() => {
    if (!mounted && box.current !== null) {
      release(box.current);
    }
  }, [box, mounted]);
  return mounted;
}

// The body of a closed `<details>` carries no attribute of its own.
const CLOSED_PART =
  '[hidden], [inert], [aria-hidden="true"], details:not([open]) > :not(summary)';

/** Whether `element` sits in a part of the page that is closed, so it takes no focus. */
export function inClosedPart(element: Element): boolean {
  return element.closest(CLOSED_PART) !== null;
}

/** The control on screen that names the region `id` in its `aria-controls`. */
function controlNaming(id: string): HTMLElement | null {
  const named = [
    ...document.querySelectorAll<HTMLElement>("[aria-controls]"),
  ].filter((each) =>
    each.getAttribute("aria-controls")?.split(" ").includes(id),
  );
  return named.find((each) => !inClosedPart(each) && drawn(each)) ?? null;
}

// `checkVisibility` is newer than some supported browsers. Without it, only a
// control the stylesheet hides is missed.
function drawn(element: HTMLElement): boolean {
  return (
    typeof element.checkVisibility !== "function" ||
    element.checkVisibility({ visibilityProperty: true })
  );
}

/** Where focus meant for `element` lands: on it, or while it sits in a closed part,
 * on the control on screen that opens that part, if there is one. */
export function focusableStandIn(element: HTMLElement): HTMLElement {
  if (!inClosedPart(element)) {
    return element;
  }
  let region = element.closest<HTMLElement>("[id]");
  while (region !== null) {
    const control = controlNaming(region.id);
    // An expanded control opens nothing: its region is not the closed part.
    if (control !== null && control.getAttribute("aria-expanded") !== "true") {
      return control;
    }
    region = region.parentElement?.closest<HTMLElement>("[id]") ?? null;
  }
  return element;
}

/** Focuses the control that opened a layer. The part of the page it sits in can
 * close under that layer. */
export function focusTrigger(
  trigger: RefObject<HTMLElement | null>,
  options?: FocusOptions,
): void {
  if (trigger.current) {
    focusableStandIn(trigger.current).focus(options);
  }
}

/** When code closes a body that holds focus, focus goes to the control naming it in
 * `aria-controls`; `inert` would drop it to the page. */
export function useFocusHandBack(body: string, open: boolean) {
  const was = useRef(open);
  useLayoutEffect(() => {
    const closed = was.current && !open;
    was.current = open;
    if (
      closed &&
      document.getElementById(body)?.contains(document.activeElement)
    ) {
      controlNaming(body)?.focus();
    }
  }, [body, open]);
}

// While open the box follows its content to each new height; a new width only
// re-measures. A hidden box has no height to move from, so it returns unmoved.
function follow(
  element: HTMLElement,
  ends: FoldEnds,
  current: () => boolean,
): () => void {
  let rest: number | null = null;
  const measure = () => {
    rest = element.getClientRects().length > 0 ? ends(element).open : null;
  };
  const settle = () => {
    if (!current() || !element.hasAttribute(FOLDING)) {
      return;
    }
    element.style.setProperty("height", `${ends(element).open}px`);
    const moving = element.getAnimations().filter(isHeight);
    if (moving.length > 0) {
      void Promise.allSettled(moving.map((each) => each.finished)).then(settle);
      return;
    }
    release(element);
    measure();
  };
  const resized = () => {
    if (!current()) {
      return;
    }
    if (element.hasAttribute(FOLDING)) {
      element.style.setProperty("height", `${ends(element).open}px`);
      return;
    }
    const before = rest;
    measure();
    if (before === null || rest === null || Math.abs(rest - before) < 0.5) {
      return;
    }
    moveTo(element, before, rest);
    settle();
  };
  measure();
  const observer =
    typeof ResizeObserver === "function" ? new ResizeObserver(resized) : null;
  for (const child of element.children) {
    observer?.observe(child);
  }
  settle();
  return () => observer?.disconnect();
}

function moves(element: HTMLElement): boolean {
  return typeof element.getAnimations === "function";
}

// A box already moving turns from where it is.
function moveTo(element: HTMLElement, from: number, to: number) {
  if (!element.hasAttribute(FOLDING)) {
    element.style.setProperty("height", `${from}px`);
    element.setAttribute(FOLDING, "");
    // A layout read commits the start height, so the next one transitions.
    element.getBoundingClientRect();
  }
  element.style.setProperty("height", `${to}px`);
}

function isHeight(animation: Animation): boolean {
  return (
    "transitionProperty" in animation &&
    animation.transitionProperty === "height"
  );
}

function release(element: HTMLElement) {
  element.style.removeProperty("height");
  element.removeAttribute(FOLDING);
}
