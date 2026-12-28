// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type FocusEvent as ReactFocusEvent,
  type ReactNode,
  type RefObject,
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { createPortal } from "react-dom";
import { isImeCommit } from "../lib/imecommit";
import { coveredByLayer } from "./dialogfocus";
import { onFontsLoaded } from "./fontsloaded";
import { useHoverIntent } from "./hoverintent";
import { hidesLines } from "./lineclamp";
import { useTopLayer } from "./toplayer";
import "./tooltip.css";

// The gap between the anchor's box and the tip, and the margin the tip keeps
// from the viewport's own edges.
const ANCHOR_GAP = 6;
const VIEWPORT_MARGIN = 8;

/** `below-end` hangs the tip under the anchor, flush with its end edge. */
export type TipSide = "above" | "below-end";

type TipFrame = Readonly<{
  left: number;
  // Exactly one of these is set, for the same reason as the select popup's
  // frame: a tip placed above the anchor is anchored by its bottom, because
  // anchoring it by `top` would need its height before it has painted.
  top?: number;
  bottom?: number;
}>;

/**
 * Where the tip goes: above the anchor by default, below it when the room
 * above is not enough, and never past the viewport's side edges. `below-end`
 * turns the preference over, for a glyph whose line above must stay readable.
 *
 * Above by default because these anchors are headings and row labels — what a
 * reader wants next is directly under them, and a tip that covers it answers
 * one question by hiding the next.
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
  // The clamp reads left-to-right: never past the right edge, never before the
  // left margin. VIEWPORT_MARGIN wins when the tip is wider than the viewport,
  // which is a tip that has to overflow somewhere and does it on the side the
  // reader is not reading from.
  const left = Math.max(VIEWPORT_MARGIN, Math.min(start, rightEdge));
  return below
    ? { left, top: rect.bottom + ANCHOR_GAP }
    : { left, bottom: view.height - rect.top + ANCHOR_GAP };
}

// The anchor has scrolled out of sight, so the tip has nothing left to point
// at. A box of zeros is NOT that case: it means nothing has been laid out (a
// jsdom render, an anchor inside a collapsed section), and there is no position
// to judge yet.
function outOfView(rect: DOMRect, viewHeight: number): boolean {
  const laidOut = rect.width > 0 || rect.height > 0;
  return laidOut && (rect.bottom <= 0 || rect.top >= viewHeight);
}

/**
 * Anchor the tip to its trigger's box.
 *
 * Portalled and fixed rather than positioned inside the trigger, because every
 * trigger this serves is truncating — which means it sits under an
 * `overflow: hidden` that would clip the tip exactly as it clips the text.
 *
 * Deliberately NOT the select's `useAnchoredPopup`: that one sizes its popup to
 * the trigger's width and gives it a scrollable max-height, which are the two
 * things a tip must not do — it is as wide as its own wrapped text needs and it
 * never scrolls. Sharing the hook would mean adding both as options to the
 * control that has the least room for a regression.
 */
function useTipFrame(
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

// A tip is worth showing only for a string the row could not fit. A name the
// reader can already read in full needs no tip. A string drawn in parts (an
// address's mailbox and domain) is cut when any part is. Text drawn for a
// screen reader alone (`sr-only`) is never on screen, so it is never cut.
function clipped(element: Element | null): boolean {
  return (
    element !== null &&
    !element.classList.contains("sr-only") &&
    (element.scrollWidth > element.clientWidth ||
      clampedLines(element) ||
      Array.from(element.children).some(clipped))
  );
}

// Asks for the clamp itself: a box under `overflow: visible` draws text taller
// than itself whole.
function clampedLines(element: Element): boolean {
  if (!hidesLines(element)) {
    return false;
  }
  const lines =
    getComputedStyle(element).getPropertyValue("-webkit-line-clamp");
  return lines !== "" && lines !== "none";
}

/** A control's own name is always worth showing: it is not on screen at all. */
function always(): boolean {
  return true;
}

type Tooltip<T extends HTMLElement> = Readonly<{
  /** Goes on the element that truncates. */
  ref: RefObject<T | null>;
  /** Spread onto the same element: what opens, closes and describes the tip. */
  trigger: Readonly<{
    "aria-describedby"?: string;
    tabIndex?: number;
    "data-tooltip-stop"?: "";
    onPointerEnter: () => void;
    onPointerLeave: () => void;
    onFocus: (event: ReactFocusEvent<HTMLElement>) => void;
    onBlur: () => void;
    onClickCapture?: (event: Readonly<{ detail: number }>) => void;
  }>;
  /** Render inside the same element; it portals to the body regardless. */
  tip: ReactNode;
}>;

export type { Tooltip };

/**
 * Reveal, on hover or focus, a string that its own row had to truncate.
 *
 * A hook rather than a wrapping component because the three strings that need
 * this are an `h1`, a breadcrumb `span` and a rail row's `span`: a wrapper
 * would either add an element inside a heading whose one job is to BE the
 * heading, or take an `as` prop and carry the ref-typing that comes with it.
 * The caller keeps its own element and spreads this onto it.
 *
 * The tip appears only when the text is actually clipped, measured at the
 * moment of hover rather than at render — the same string is clipped at one
 * window width and whole at the next, and no render happens in between.
 *
 * The element type is the caller's to name (`useTruncationTooltip<HTMLSpanElement>`)
 * so the ref this hands back fits the element it goes on. A ref typed to
 * HTMLElement would not: a `Ref<HTMLSpanElement>` may be written by React with
 * any span, which a holder of the wider type cannot promise to accept.
 *
 * Without `text` the tip says what the element draws, for words a child decides.
 */
export function useTruncationTooltip<T extends HTMLElement = HTMLElement>(
  text?: string,
): Tooltip<T> {
  return useTip<T>(text, clipped, true);
}

/**
 * `useTruncationTooltip` for an anchor that wraps its own control, such as a
 * link. Focus on that control raises the tip, so the anchor takes no tab stop.
 */
export function useTruncationTooltipAround<T extends HTMLElement = HTMLElement>(
  text?: string,
): Tooltip<T> {
  return useTip<T>(text, clipped, false);
}

/**
 * A control's name, on hover and on focus, for a control that cannot draw it.
 *
 * The icon-only button is the case: `aria-label` carries the name to a screen
 * reader, and without this a sighted reader is left to recognise a glyph. Same
 * machinery as `useTruncationTooltip` above — the two differ only in WHEN the
 * tip is worth showing, and in whether the anchor needs a tab stop, which a
 * button already has.
 *
 * `aria-describedby`, never the name: the control owns its name already, and a
 * tip that repeated it would make the control announce itself twice.
 *
 * `refusedBy` is the id of the sentence that refuses the control. The tip then
 * says it after `text`, read off the page, and a press raises the tip too,
 * since a finger has no hover.
 */
export function useTooltip<T extends HTMLElement = HTMLElement>(
  text: string,
  side: TipSide = "above",
  refusedBy?: string,
): Tooltip<T> {
  const says = useCallback(
    () => tipText(text, refusedBy && sentenceOf(refusedBy)),
    [text, refusedBy],
  );
  const refused = refusedBy !== undefined;
  return useTip<T>(refused ? undefined : text, always, false, {
    side,
    onPress: refused,
    says,
  });
}

/**
 * What a verb's hover shows: its name, then the one sentence beside it. A
 * worded verb whose hover is its `title` uses it for the same text.
 */
export function tipText(label: string, sentence?: string): string {
  return sentence ? `${label}. ${sentence}` : label;
}

/**
 * The sentence that refuses `button`, raised by hover, focus and a press.
 *
 * It listens on the button itself, so a control gains and loses its refusal
 * without a wrapper that would remount it. The sentence is read off the page
 * by id. A dialog prints it as a line, and a page may print it right beside
 * the button, so there no tip repeats it.
 */
export function useRefusalTooltip(
  button: RefObject<HTMLElement | null>,
  sentenceId: string,
): ReactNode {
  const says = useCallback(() => sentenceOf(sentenceId), [sentenceId]);
  const worthShowing = useCallback(
    (anchor: HTMLElement | null) =>
      anchor !== null &&
      anchor.closest(".modal") === null &&
      says() !== "" &&
      !printedBeside(anchor, sentenceId),
    [says, sentenceId],
  );
  const { ref, trigger, tip } = useTip<HTMLElement>(
    undefined,
    worthShowing,
    false,
    {
      onPress: true,
      says,
    },
  );
  // Layout effect, so a dialog or panel that focuses the button as it opens
  // is already heard.
  useLayoutEffect(() => {
    const listening = new AbortController();
    const { signal } = listening;
    const control = button.current;
    ref.current = control;
    control?.addEventListener("pointerenter", trigger.onPointerEnter, {
      signal,
    });
    control?.addEventListener("pointerleave", trigger.onPointerLeave, {
      signal,
    });
    control?.addEventListener("focus", trigger.onFocus, { signal });
    control?.addEventListener("blur", trigger.onBlur, { signal });
    if (trigger.onClickCapture) {
      control?.addEventListener("click", trigger.onClickCapture, { signal });
    }
    return () => listening.abort();
  });
  return tip;
}

function sentencesAt(ids: string): HTMLElement[] {
  return ids.split(/\s+/).flatMap((id) => document.getElementById(id) ?? []);
}

function sentenceOf(ids: string): string {
  return sentencesAt(ids)
    .map((element) => element.textContent?.trim())
    .filter(Boolean)
    .join(" ");
}

// How near a printed sentence stands to read as the button's own line. A tip
// raised over one this near would cover it.
const BESIDE = 48;

// The words are measured, since their paragraph may run on to the button. A
// sentence hidden from sight has no box, and one drawn for a screen reader alone
// sits in a 1px one, so neither stands beside anything.
function printedBeside(anchor: HTMLElement, ids: string): boolean {
  const own = anchor.getBoundingClientRect();
  return sentencesAt(ids).every((element) => {
    const words = document.createRange();
    words.selectNodeContents(element);
    const line = words.getBoundingClientRect();
    return (
      line.width > 0 &&
      element.getBoundingClientRect().width > 1 &&
      Math.max(own.left - line.right, line.left - own.right) <= BESIDE &&
      Math.max(own.top - line.bottom, line.top - own.bottom) <= BESIDE
    );
  });
}

/**
 * The exact reading behind a rounded figure, on hover and on focus.
 *
 * Always worth showing, and the anchor takes a tab stop. A figure is not a
 * control, so without one the exact amount is reachable by pointer only.
 * With `tabStop` false only the pointer raises it, so the anchor carries the
 * text as its description.
 */
export function useDetailTooltip<T extends HTMLElement = HTMLElement>(
  text: string,
  tabStop = true,
): Tooltip<T> {
  return useTip<T>(text, always, tabStop);
}

// Only a control that opens a menu or popover claims `aria-haspopup`; a
// disclosure toggle is `aria-expanded` alone, and its tip must stay.
const OPEN_POPUP =
  '[aria-expanded="true"][aria-haspopup]:not([aria-haspopup="false"])';

// Whether the anchor is, or holds, the control whose menu or popover is open.
function hasOpenPopup(anchor: HTMLElement | null): boolean {
  return (
    anchor?.matches(OPEN_POPUP) === true ||
    anchor?.querySelector(OPEN_POPUP) != null
  );
}

// A tip that covers the popup its own control just opened hides the menu's
// first items, so it steps aside the moment the popup's `aria-expanded` flips.
function useClosesWithPopup(
  open: boolean,
  anchor: RefObject<HTMLElement | null>,
  close: () => void,
): void {
  useEffect(() => {
    const node = anchor.current;
    if (!open || !node) {
      return;
    }
    const watch = new MutationObserver(() => {
      if (hasOpenPopup(node)) {
        close();
      }
    });
    watch.observe(node, {
      attributes: true,
      attributeFilter: ["aria-expanded"],
      subtree: true,
    });
    return () => watch.disconnect();
  }, [open, anchor, close]);
}

/**
 * Escape hides the tip wherever focus sits (WCAG 2.2 SC 1.4.13). Captured on
 * the window: a layer under the tip opened first and would hear Escape first.
 */
export function useEscapeDismisses(
  open: boolean,
  anchor: RefObject<HTMLElement | null>,
  raisedBy: RefObject<"pointer" | "focus">,
  close: () => void,
): void {
  useEffect(() => {
    if (!open) {
      return;
    }
    const onKey = (event: KeyboardEvent) => {
      if (
        event.key !== "Escape" ||
        event.defaultPrevented ||
        isImeCommit({ nativeEvent: event }) ||
        coveredByLayer(anchor.current)
      ) {
        return;
      }
      close();
      // A focus-raised tip was not asked for, so Escape still leaves the layer.
      // The same holds for a tip on a control whose own popup is open. The
      // press is that popup's to close, and a swallowed one leaves it up.
      if (raisedBy.current === "pointer" && !hasOpenPopup(anchor.current)) {
        event.preventDefault();
        event.stopPropagation();
      }
    };
    globalThis.addEventListener("keydown", onKey, true);
    return () => globalThis.removeEventListener("keydown", onKey, true);
  }, [open, anchor, raisedBy, close]);
}

// A tap on bare page moves no focus in iOS Safari, so blur alone would leave
// a tapped tip up.
function usePressElsewhereCloses(
  open: boolean,
  anchor: RefObject<HTMLElement | null>,
  close: () => void,
): void {
  useEffect(() => {
    if (!open) {
      return;
    }
    const onPress = (event: PointerEvent) => {
      if (
        event.target instanceof Node &&
        !anchor.current?.contains(event.target)
      ) {
        close();
      }
    };
    globalThis.addEventListener("pointerdown", onPress, true);
    return () => globalThis.removeEventListener("pointerdown", onPress, true);
  }, [open, anchor, close]);
}

function ownWords(anchor: HTMLElement | null): string {
  return anchor?.textContent ?? "";
}

/**
 * The tip itself: what opens it, what closes it, and where it is drawn.
 *
 * `worthShowing` is asked at the moment of hover rather than at render, because
 * the same string is clipped at one window width and whole at the next and no
 * render happens in between. `earnsTabStop` says whether the anchor needs a tab
 * stop of its own — a truncated heading does, and a button already has one.
 *
 * `onPress` lets a press raise the tip, and `says` gives the words where `text`
 * does not.
 */
function useTip<T extends HTMLElement>(
  text: string | undefined,
  worthShowing: (anchor: T | null) => boolean,
  earnsTabStop: boolean,
  {
    side = "above",
    onPress = false,
    says = ownWords,
  }: Readonly<{
    side?: TipSide;
    onPress?: boolean;
    says?: (anchor: T | null) => string;
  }> = {},
) {
  const anchor = useRef<T | null>(null);
  const box = useRef<HTMLDivElement | null>(null);
  const [open, setOpen] = useState(false);
  const [drawn, setDrawn] = useState("");
  useTopLayer(box, open);
  // Whether the text is clipped AT REST, which is a different question from
  // whether to show the tip now: this one decides whether the element is worth
  // a tab stop, and it has to be answered before anybody reaches it.
  const [reachable, setReachable] = useState(false);
  const id = useId();
  const close = useCallback(() => setOpen(false), []);
  const frame = useTipFrame(anchor, box, open, close, side);

  // Measured after every render, not when `text` changes: the room for the text
  // moves with things this hook never sees. Setting the same answer is a no-op.
  useLayoutEffect(() => {
    if (earnsTabStop) {
      setReachable(worthShowing(anchor.current));
    }
  });

  useEffect(() => {
    if (!earnsTabStop) {
      return;
    }
    const measure = () => setReachable(worthShowing(anchor.current));
    // A late web font can rewrap the text with no resize and no render. One that
    // landed after the layout effect measured, before this subscribed, is read now.
    const stopFonts = onFontsLoaded(measure);
    measure();
    globalThis.addEventListener("resize", measure);
    // A narrower column or a folded rail resizes the box with no render here:
    // a list table's rows do not re-render on a width change.
    const boxResized =
      typeof ResizeObserver === "undefined"
        ? null
        : new ResizeObserver(measure);
    if (anchor.current) {
      boxResized?.observe(anchor.current);
    }
    return () => {
      stopFonts();
      globalThis.removeEventListener("resize", measure);
      boxResized?.disconnect();
    };
  }, [earnsTabStop, worthShowing]);

  // Which of the two ways the tip is up matters to the Escape key alone.
  const raisedBy = useRef<"pointer" | "focus">("focus");
  const reveal = useCallback(
    (by: "pointer" | "focus") => {
      const worth = worthShowing(anchor.current);
      setReachable(worth);
      const shown = worth && !hasOpenPopup(anchor.current);
      if (shown) {
        raisedBy.current = by;
        setDrawn(says(anchor.current));
      }
      setOpen(shown);
    },
    [worthShowing, says],
  );
  const revealForPointer = useCallback(() => reveal("pointer"), [reveal]);
  const revealForFocus = useCallback(() => reveal("focus"), [reveal]);
  // A pointer's press, or a key's on the control itself. Enter in a field of
  // the form presses it too, and a tip raised there has no blur to close it.
  const revealForPress = useCallback(
    (event: Readonly<{ detail: number }>) => {
      if (
        event.detail > 0 ||
        anchor.current?.contains(document.activeElement)
      ) {
        reveal("pointer");
      }
    },
    [reveal],
  );
  // Pointer reveal waits for intent; focus does not. A reader who tabbed here
  // has said what they want outright, and there is no pointer to measure.
  // A tip the anchor's focus still asks for outlasts the pointer leaving it;
  // blur or Escape closes it instead.
  const closeForPointer = useCallback(() => {
    if (!anchor.current?.contains(document.activeElement)) {
      setOpen(false);
    }
  }, []);
  const hover = useHoverIntent(revealForPointer, closeForPointer, {
    ownsState: true,
  });
  // The words change under an open tip when a live control is refused.
  useLayoutEffect(() => {
    if (open) {
      setDrawn(says(anchor.current));
    }
  }, [open, says]);
  useEscapeDismisses(open, anchor, raisedBy, close);
  useClosesWithPopup(open, anchor, close);
  usePressElsewhereCloses(open, anchor, close);

  return {
    ref: anchor,
    trigger: {
      "aria-describedby": open ? id : undefined,
      // A truncated string is the one case where a heading or a label earns a
      // tab stop: without it the whole of it is reachable by pointer only.
      // Untruncated, it earns nothing and takes none.
      tabIndex: earnsTabStop && reachable ? 0 : undefined,
      // Styled in tooltip.css: a tab stop made here is no control, so it has
      // no ring of its own.
      "data-tooltip-stop":
        earnsTabStop && reachable ? ("" as const) : undefined,
      onPointerEnter: hover.onPointerEnter,
      onPointerLeave: hover.onPointerLeave,
      onFocus: revealForFocus,
      onBlur: close,
      // Capture, since the control stops the press it refuses.
      onClickCapture: onPress ? revealForPress : undefined,
    },
    tip: open
      ? createPortal(
          <div
            className={frame ? "tooltip" : "tooltip tooltip-unmeasured"}
            id={id}
            ref={box}
            popover="manual"
            role="tooltip"
            // Only the MEASURED placement is inline, because only it is a
            // number the render worked out; the state before it is a class.
            style={
              frame
                ? { left: frame.left, top: frame.top, bottom: frame.bottom }
                : undefined
            }
          >
            {text ?? drawn}
          </div>,
          document.body,
        )
      : null,
  };
}
