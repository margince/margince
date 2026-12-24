// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type RefObject, useMemo, useSyncExternalStore } from "react";

type ScrollAxis = "inline" | "block";

/**
 * What the region is called: a phrase of the caller's own, or the id of a
 * heading already on the box, so a reader does not hear the same words twice.
 */
export type ScrollRegionName = string | Readonly<{ labelledBy: string }>;

/** Spread onto the scrolling box. Empty while it has nothing hidden to reach. */
type ScrollRegion = Readonly<{
  tabIndex?: 0;
  role?: "region";
  "aria-label"?: string;
  "aria-labelledby"?: string;
}>;

/** Whether a box is holding more than it is showing along `axis`. */
function overflows(element: HTMLElement | null, axis: ScrollAxis): boolean {
  if (element === null) {
    return false;
  }
  if (axis === "block") {
    return element.scrollHeight - element.clientHeight > 1;
  }
  return element.scrollWidth - element.clientWidth > 1;
}

/** Which ends of a sideways box hold content out of view. */
export type ClippedEdges = Readonly<{ start: boolean; end: boolean }>;

type EdgeKey = "none" | "start" | "end" | "both";

const EDGES: Record<EdgeKey, ClippedEdges> = {
  none: { start: false, end: false },
  start: { start: true, end: false },
  end: { start: false, end: true },
  both: { start: true, end: true },
};

/**
 * The ends a sideways scroll hides, from the three numbers a browser reports.
 * `scrollLeft` is negative in a right-to-left box, so its size is what counts.
 * The pixel of slack keeps sub-pixel rounding from reading as a clipped edge.
 */
export function clippedEdges(
  box: Readonly<{
    scrollLeft: number;
    scrollWidth: number;
    clientWidth: number;
  }>,
): ClippedEdges {
  return EDGES[edgeKey(box)];
}

function edgeKey(
  box: Readonly<{
    scrollLeft: number;
    scrollWidth: number;
    clientWidth: number;
  }>,
): EdgeKey {
  const hidden = box.scrollWidth - box.clientWidth;
  if (hidden <= 1) {
    return "none";
  }
  const scrolled = Math.abs(box.scrollLeft);
  const start = scrolled > 1;
  const end = scrolled < hidden - 1;
  if (start === end) {
    return start ? "both" : "none";
  }
  return start ? "start" : "end";
}

/** A sideways box's own class, with the class of each end it clips. */
export function clippedClass(base: string, edges: ClippedEdges): string {
  return [
    base,
    edges.start ? "is-clipped-start" : "",
    edges.end ? "is-clipped-end" : "",
  ]
    .filter(Boolean)
    .join(" ");
}

/**
 * Follows which ends of a sideways box are clipped. It is read again on every
 * render, on a scroll, and on a resize of the box or anything in it.
 */
export function useClippedEdges(
  box: RefObject<HTMLElement | null>,
): ClippedEdges {
  const subscribe = useMemo(() => watchEdges(box), [box]);
  const key = useSyncExternalStore<EdgeKey>(
    subscribe,
    () => (box.current ? edgeKey(box.current) : "none"),
    () => "none",
  );
  return EDGES[key];
}

// The box is read when React subscribes, after the commit that mounted it.
function watchEdges(box: RefObject<HTMLElement | null>) {
  return (changed: () => void) => {
    const element = box.current;
    if (!element) {
      return () => undefined;
    }
    element.addEventListener("scroll", changed, { passive: true });
    const unwatch = watchSize(element, changed);
    return () => {
      element.removeEventListener("scroll", changed);
      unwatch();
    };
  };
}

// The box and everything in it: a sidebar, a rail or a row that grew moves the
// edge with no window resize.
function watchSize(
  element: HTMLElement | null,
  changed: () => void,
): () => void {
  if (!element || typeof ResizeObserver === "undefined") {
    return () => undefined;
  }
  const observer = new ResizeObserver(changed);
  observer.observe(element);
  for (const child of element.children) {
    observer.observe(child);
  }
  return () => observer.disconnect();
}

/**
 * Make a box that scrolls reachable, and only then: sideways, or downward for a
 * `block` box such as a popover capped to the room below it.
 *
 * A region holding content past its edge is content pointer users can
 * drag to and keyboard users cannot reach at all, so it takes a tab stop and
 * announces itself by name. It takes neither while it fits: a tab stop in front
 * of every table in the product, most of which fit, is a cost every keyboard
 * reader pays for the few that do not. That is the same bargain
 * `useTruncationTooltip` strikes for a string that fits its row.
 */
export function useScrollRegion(
  box: RefObject<HTMLElement | null>,
  name: ScrollRegionName,
  axis: ScrollAxis = "inline",
): ScrollRegion {
  // Subscribed anew on every render, so a box that unmounts and comes back (a
  // list switching between a board and a table) is the one being watched.
  const scrolls = useSyncExternalStore(
    (changed) => watchSize(box.current, changed),
    () => overflows(box.current, axis),
    () => false,
  );
  if (!scrolls) {
    return {};
  }
  return typeof name === "string"
    ? { tabIndex: 0, role: "region", "aria-label": name }
    : { tabIndex: 0, role: "region", "aria-labelledby": name.labelledBy };
}
