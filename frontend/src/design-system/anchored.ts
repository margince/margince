// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Putting a portalled panel where its trigger is.
//
// Its own module because two controls need it and neither owns it. The
// overflow menu (overflowmenu.tsx) and the popover (popover.tsx) both hang a
// fixed panel off a button. A hook inside one of them would make the other
// import a menu to borrow arithmetic.

import { type RefObject, useEffect, useState } from "react";

// Where the portalled panel sits: beside the trigger, edge to edge on the side
// the caller names, and INSIDE the viewport on both axes.
//
// The panel is fixed, so the viewport is all the room there is — a panel placed
// below a trigger near the bottom edge puts its actions where no amount of page
// scrolling reaches them. So it opens upward when the space below cannot hold
// it, takes whichever side has more room when neither can, and is capped to
// that space so a panel with many items scrolls inside itself.
//
// Measured on OPEN and again whenever anything moves it. Scroll is listened to
// in the CAPTURE phase because a scroll event does not bubble — the trigger may
// sit inside a scrolling region, and a panel that stayed at the coordinates it
// was opened at would drift away from the button it belongs to.
export function useAnchoredToTrigger(
  open: boolean,
  trigger: RefObject<HTMLElement | null>,
  panel: RefObject<HTMLElement | null>,
  // A menu hangs off the END of its small button. A sentence's end is off at
  // the margin, so a panel it opens asks for "start", where the reading does.
  // A pill centred under what it edits asks for "center".
  align: "start" | "end" | "center" = "end",
  // A card the panel stays inside sideways. Up and down it keeps to the window
  // alone: a popover may hang below its card, as a menu does.
  within?: RefObject<HTMLElement | null> | null,
): { top: number; left: number; maxHeight: number } {
  const [at, setAt] = useState({ top: 0, left: 0, maxHeight: 0 });
  useEffect(() => {
    if (!open) {
      return;
    }
    const place = () => {
      const anchor = trigger.current?.getBoundingClientRect();
      if (!anchor) {
        return;
      }
      const width = panel.current?.offsetWidth ?? 0;
      const card = within?.current?.getBoundingClientRect();
      const floor = Math.max(MENU_EDGE_GAP, card?.left ?? 0);
      const ceiling = Math.min(
        globalThis.innerWidth - MENU_EDGE_GAP,
        card?.right ?? Infinity,
      );
      const wanted = {
        start: anchor.left,
        end: anchor.right - width,
        center: anchor.left + (anchor.width - width) / 2,
      }[align];
      setAt({
        ...verticalPlacement(anchor, wantedHeight(panel.current)),
        left: horizontalPlacement(anchor, width, wanted, floor, ceiling),
      });
    };
    place();
    globalThis.addEventListener("resize", place);
    globalThis.addEventListener("scroll", place, true);
    // The panel's own size is the other thing that moves it, and nothing else
    // reports it. The first placement runs against a panel that is in the DOM
    // and not yet sized — this hook's own initial maxHeight is 0 — and a panel
    // whose content ARRIVES later (a verdict fetched while the popover is
    // already open) grows under a decision taken before it existed. Both leave
    // a panel placed for a height it does not have.
    //
    // TWO observers, because one of them is blind exactly where this matters.
    // A ResizeObserver watches the BOX, and a panel already at its maxHeight
    // has a box that does not move: content added past the cap grows
    // scrollHeight and nothing else, so the observer never fires and the
    // placement that capped it stands. That is the same trap offsetHeight
    // sets, reached the other way round.
    const sized = new ResizeObserver(place);
    const changed = new MutationObserver(place);
    if (panel.current) {
      sized.observe(panel.current);
      changed.observe(panel.current, {
        childList: true,
        subtree: true,
        characterData: true,
      });
    }
    return () => {
      sized.disconnect();
      changed.disconnect();
      globalThis.removeEventListener("resize", place);
      globalThis.removeEventListener("scroll", place, true);
    };
  }, [open, trigger, panel, align, within]);
  return at;
}

// How tall the panel WANTS to be, which is not how tall it currently is.
//
// scrollHeight, never offsetHeight. The panel is capped to the room on the side
// it opened toward and scrolls inside itself past that, so a panel that opened
// downward into 100px of space REPORTS an offsetHeight of 100 however much
// content it holds — and `height <= below` is then trivially true, forever.
// The decision to open downward became its own justification, and a popover
// whose button sat below the fold could never flip up to reveal it.
//
// scrollHeight answers the question the placement is actually asking: given
// everything this panel has to show, is there room below for it?
function wantedHeight(el: HTMLElement | null): number {
  if (!el) {
    return 0;
  }
  return Math.max(el.scrollHeight, el.offsetHeight);
}

// Below the trigger while the panel fits there, above it when it does not, and
// on the roomier side when neither fits — capped to that side either way.
//
// Exported for its own test: jsdom gives every element a zero-sized rectangle,
// so the only way to state this rule as a test is to state it over the
// measurements themselves.
export function verticalPlacement(
  anchor: DOMRect,
  height: number,
): { top: number; maxHeight: number } {
  const below = globalThis.innerHeight - anchor.bottom - MENU_EDGE_GAP * 2;
  const above = anchor.top - MENU_EDGE_GAP * 2;
  const opensDown = height <= below || below >= above;
  if (opensDown) {
    return { top: anchor.bottom + MENU_EDGE_GAP, maxHeight: below };
  }
  return {
    top: Math.max(MENU_EDGE_GAP, anchor.top - MENU_EDGE_GAP - height),
    maxHeight: above,
  };
}

// A panel too wide to hang from either edge of its trigger spans the screen, so
// it centres while it covers the trigger. A narrower one, a calendar, stays by its field.
function horizontalPlacement(
  anchor: DOMRect,
  width: number,
  wanted: number,
  floor: number,
  ceiling: number,
): number {
  const pushed = Math.max(floor, Math.min(wanted, ceiling - width));
  const fitsFrom = (left: number) => left >= floor && left + width <= ceiling;
  if (
    fitsFrom(wanted) ||
    fitsFrom(anchor.left) ||
    fitsFrom(anchor.right - width)
  ) {
    return pushed;
  }
  const even = Math.max(floor, floor + (ceiling - floor - width) / 2);
  const middle = anchor.left + anchor.width / 2;
  return even <= middle && middle <= even + width ? even : pushed;
}

// The breathing room between the panel and both the trigger above it and the
// viewport edge beside it, in px because it is arithmetic rather than a
// stylesheet value: --space-1.
export const MENU_EDGE_GAP = 4;
