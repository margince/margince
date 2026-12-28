// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type RefObject, useLayoutEffect, useState } from "react";

// The gap between the anchor's box and the tip, and the margin the tip keeps
// from the viewport's own edges.
const ANCHOR_GAP = 6;
const VIEWPORT_MARGIN = 8;

/** `below-end` hangs the tip under the anchor, flush with its end edge. */
export type TipSide = "above" | "below-end";

type TipFrame = Readonly<{
  left: number;
  // One of these is set. A tip above the anchor hangs by its bottom, because
  // `top` would need its height before it has painted.
  top?: number;
  bottom?: number;
}>;

/**
 * Where the tip goes: above the anchor by default, below it when the room
 * above is not enough, and never past the viewport's side edges. `below-end`
 * turns the preference over, for a glyph whose line above must stay readable.
 *
 * Above by default because these anchors are headings and row labels. What a
 * reader wants next is under them, and a tip there would hide it.
 */
function frameFor(
  rect: DOMRect,
  tip: DOMRect,
  view: { width: number; height: number },
  side: TipSide,
): TipFrame {
  const roomAbove = rect.top - ANCHOR_GAP - VIEWPORT_MARGIN >= tip.height;
  const roomBelow =
    view.height - rect.bottom - ANCHOR_GAP - VIEWPORT_MARGIN >= tip.height;
  const below = side === "below-end" ? roomBelow || !roomAbove : !roomAbove;
  const start = side === "below-end" ? rect.right - tip.width : rect.left;
  const rightEdge = view.width - tip.width - VIEWPORT_MARGIN;
  // Never past the right edge, never before the left margin. The margin wins
  // when the tip is wider than the viewport, so it overflows where a line ends.
  const left = Math.max(VIEWPORT_MARGIN, Math.min(start, rightEdge));
  return below
    ? { left, top: rect.bottom + ANCHOR_GAP }
    : { left, bottom: view.height - rect.top + ANCHOR_GAP };
}

// The anchor has scrolled out of sight, so the tip has nothing left to point
// at. A box of zeros is not that case: nothing has been laid out yet, as in a
// collapsed section or a test DOM.
function outOfView(rect: DOMRect, viewHeight: number): boolean {
  const laidOut = rect.width > 0 || rect.height > 0;
  return laidOut && (rect.bottom <= 0 || rect.top >= viewHeight);
}

/**
 * Anchor the tip to its trigger's box.
 *
 * Fixed and portalled, because a trigger that truncates sits under an
 * `overflow: hidden` that would clip the tip too. Not the select's
 * `useAnchoredPopup`, which takes the trigger's width and scrolls: a tip is as
 * wide as its text and never scrolls.
 */
export function useTipFrame(
  anchor: RefObject<HTMLElement | null>,
  tip: RefObject<HTMLElement | null>,
  open: boolean,
  onLost: () => void,
  side: TipSide,
): TipFrame | null {
  const [frame, setFrame] = useState<TipFrame | null>(null);
  // In render, so a tip raised again never starts from its last place.
  if (!open && frame !== null) {
    setFrame(null);
  }

  // Layout effect, not effect: the position is computed before the browser
  // paints, so the tip never appears at the wrong place for one frame.
  useLayoutEffect(() => {
    if (!open) {
      return;
    }
    const place = () => {
      const element = anchor.current;
      const box = tip.current;
      if (!element || !box) {
        return;
      }
      const rect = element.getBoundingClientRect();
      const view = {
        width: globalThis.innerWidth,
        height: globalThis.innerHeight,
      };
      if (outOfView(rect, view.height)) {
        onLost();
        return;
      }
      setFrame(frameFor(rect, box.getBoundingClientRect(), view, side));
    };
    place();
    // Capture phase: scroll does not bubble, so a listener on the window never
    // hears the scroller the anchor actually sits in otherwise.
    globalThis.addEventListener("scroll", place, true);
    globalThis.addEventListener("resize", place);
    return () => {
      globalThis.removeEventListener("scroll", place, true);
      globalThis.removeEventListener("resize", place);
    };
  }, [open, anchor, tip, onLost, side]);

  return frame;
}
