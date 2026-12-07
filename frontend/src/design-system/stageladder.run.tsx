// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ChevronLeft, ChevronRight } from "lucide-react";
import {
  type ReactNode,
  type RefObject,
  useCallback,
  useLayoutEffect,
  useRef,
} from "react";
import { useT } from "../i18n";
import { useScrollRegion } from "./atoms";
import { onFontsLoaded } from "./fontsloaded";
import { IconAction } from "./iconaction";
import { usePrefersReducedMotion } from "./motion";
import {
  type ClippedEdges,
  clippedClass,
  useClippedEdges,
} from "./scrollregion";
import type { StageStep } from "./stageladder";

/**
 * The scrolling row of open stages that both shapes of `StageLadder` draw. It
 * comes to rest on the current stage. A clipped end fades and carries a button
 * that pages the row that way. `children` is the list of stages.
 */
export function LadderRun({
  label,
  steps,
  children,
}: Readonly<{
  label: string;
  steps: readonly StageStep[];
  children: ReactNode;
}>) {
  const runRef = useRef<HTMLDivElement>(null);
  // A refused ladder holds no rung that takes focus, so an overflowing run
  // needs its own keyboard stop. The hook gives one only while it overflows.
  const region = useScrollRegion(runRef, label);
  const holdPlace = useRest(runRef, restingStage(steps));
  const edges = useClippedEdges(runRef);
  return (
    <RunPager runRef={runRef} edges={edges} onPage={holdPlace}>
      {/* The scroller is a box of its own because the region it may
          become would otherwise replace the list's role. */}
      <div className={runClass(edges)} ref={runRef} {...region}>
        {children}
      </div>
    </RunPager>
  );
}

// A way out is shown while the record stands on it or the move to it is on
// offer. One the reader may not take and the record never took says nothing.
export function isOfferedExit(step: StageStep): boolean {
  return step.terminal === true && (step.current === true || !!step.onPick);
}

// Keeps the run at rest on rung `settleOn` until the reader moves it. The pager
// marks its press itself: the smooth scroll it starts has not moved the run yet.
function useRest(
  runRef: RefObject<HTMLDivElement | null>,
  settleOn: number,
): () => void {
  const readerMoved = useRef(false);
  const holdPlace = useCallback(() => {
    readerMoved.current = true;
  }, []);
  useLayoutEffect(() => {
    const scroller = runRef.current;
    if (!scroller) {
      return;
    }
    readerMoved.current = false;
    let rested = settle(scroller, settleOn);
    const movedOff = () =>
      Math.abs(scroller.scrollLeft - inRange(scroller, rested)) > 0.5;
    const resized = () => {
      const focused = document.activeElement;
      if (
        focused !== scroller &&
        focused instanceof HTMLElement &&
        scroller.contains(focused)
      ) {
        // Focus outranks the reader's scroll: keys act on the focused rung, so it stays seen.
        // Not scrollIntoView: it scrolls the page too, back to a ladder the reader left.
        scroller.scrollLeft += inViewShift(
          focused.getBoundingClientRect(),
          scroller,
        );
      } else if (movedOff()) {
        holdPlace();
      } else if (!readerMoved.current) {
        rested = settle(scroller, settleOn);
      }
    };
    // A shrinking run clamps its scroll before the observer settles it, so that
    // scroll is the run's own. A wheel down the page never scrolls the run.
    const scrolled = () => {
      if (movedOff()) {
        holdPlace();
      }
    };
    const focusLeft = () => {
      if (!movedOff()) {
        readerMoved.current = false;
      }
    };
    // Not watchSize: it adds one font listener per box, and this run watches two.
    const observer =
      typeof ResizeObserver === "undefined"
        ? undefined
        : new ResizeObserver(resized);
    observer?.observe(scroller);
    const list = scroller.firstElementChild;
    if (list) {
      observer?.observe(list);
      // Two rungs can trade width and leave the list's width as it was. A rung's
      // padding widens it too, so its border box is the one watched.
      for (const rung of list.children) {
        observer?.observe(rung, { box: "border-box" });
      }
    }
    scroller.addEventListener("scroll", scrolled, { passive: true });
    scroller.addEventListener("focusin", holdPlace);
    scroller.addEventListener("focusout", focusLeft);
    // The fonts as well: where nothing lays the page out, the observer never fires.
    const stopFonts = onFontsLoaded(resized);
    return () => {
      stopFonts();
      observer?.disconnect();
      scroller.removeEventListener("scroll", scrolled);
      scroller.removeEventListener("focusin", holdPlace);
      scroller.removeEventListener("focusout", focusLeft);
    };
  }, [runRef, settleOn, holdPlace]);
  return holdPlace;
}

// Returns where the run came to rest, as the browser clamped it.
function settle(scroller: HTMLElement, settleOn: number): number {
  // The browser clamps past either end, so a ladder that fits stays put.
  scroller.scrollLeft += restShift(scroller, settleOn);
  return scroller.scrollLeft;
}

// Measured against the scroller's own box, so no ancestor needs a position.
function restShift(scroller: HTMLElement, settleOn: number): number {
  const rung = scroller.firstElementChild?.children[settleOn];
  return rung
    ? restingShift(rung.getBoundingClientRect(), scroller)
    : -scroller.scrollLeft;
}

// Where the browser leaves a scroll at `place` within the run's current range.
// A right-to-left run scrolls from 0 into negative values, so the sign holds.
function inRange(scroller: HTMLElement, place: number): number {
  const range = Math.max(0, scroller.scrollWidth - scroller.clientWidth);
  return Math.sign(place) * Math.min(Math.abs(place), range);
}

/**
 * How far the run scrolls to show a focused rung clear of both fades. One
 * wider than the room between them rests its start past the start fade.
 */
function inViewShift(rungBox: DOMRect, scroller: HTMLElement): number {
  const runBox = scroller.getBoundingClientRect();
  const room = fadeRoom(getComputedStyle(scroller));
  if (rungBox.width > runBox.width - 2 * room) {
    return restingShift(rungBox, scroller);
  }
  if (rungBox.left < runBox.left + room) {
    return rungBox.left - (runBox.left + room);
  }
  return Math.max(0, rungBox.right - (runBox.right - room));
}

// The room a clipped end's fade and button take, held as the run's scroll padding.
function fadeRoom(style: CSSStyleDeclaration): number {
  return Number.parseFloat(style.scrollPaddingInlineStart) || 0;
}

// The rung the run centres on: where the record stands, or, for a record that
// has taken a way out, the last stage it climbed. A record the pipeline cannot
// place leaves the run at its start.
function restingStage(steps: readonly StageStep[]): number {
  const run = steps.filter((step) => !step.terminal);
  const here = run.findIndex((step) => step.current);
  const tookWayOut = steps.some((step) => step.terminal && step.current);
  return here < 0 && tookWayOut ? run.length - 1 : here;
}

/**
 * How far the run scrolls to rest on a rung. A rung that fits between the two
 * fades is centred. A wider one rests its start just past the start fade.
 */
function restingShift(rungBox: DOMRect, scroller: HTMLElement): number {
  const runBox = scroller.getBoundingClientRect();
  const style = getComputedStyle(scroller);
  const room = fadeRoom(style);
  if (rungBox.width <= runBox.width - 2 * room) {
    return (rungBox.left + rungBox.right - runBox.left - runBox.right) / 2;
  }
  return style.direction === "rtl"
    ? rungBox.right - (runBox.right - room)
    : rungBox.left - (runBox.left + room);
}

function runClass(edges: ClippedEdges) {
  return clippedClass("stage-ladder-run", edges);
}

// Most of a row per press, so the last rung in view stays in view as the
// first one after it. The reader keeps their place.
const PAGE_SHARE = 0.75;

/**
 * The buttons over a clipped end of the run. Each shows only while its end
 * hides a rung. A pressed button that goes takes no focus with it: focus moves
 * to the last rung at that end, the other button, or the run.
 */
function RunPager({
  runRef,
  edges,
  onPage,
  children,
}: Readonly<{
  runRef: RefObject<HTMLDivElement | null>;
  edges: ClippedEdges;
  onPage: () => void;
  children: ReactNode;
}>) {
  const t = useT();
  const reduced = usePrefersReducedMotion();
  const pagerRef = useRef<HTMLDivElement>(null);
  const pressed = useRef<"start" | "end" | null>(null);
  useLayoutEffect(() => {
    const side = pressed.current;
    if (side === null || edges[side]) {
      return;
    }
    pressed.current = null;
    // A reader whose focus is already elsewhere keeps it there.
    const focused = document.activeElement;
    if (focused && focused !== document.body && focused.isConnected) {
      return;
    }
    const rungs = [
      ...(runRef.current?.querySelectorAll<HTMLButtonElement>("button") ?? []),
    ].filter((rung) => !rung.disabled);
    const nearest = side === "start" ? rungs[0] : rungs.at(-1);
    const other = pagerRef.current?.querySelector<HTMLElement>(
      ".stage-ladder-page button",
    );
    (nearest ?? other ?? runRef.current)?.focus();
  }, [edges, runRef]);
  const page = (side: "start" | "end") => {
    const scroller = runRef.current;
    if (!scroller) {
      return;
    }
    pressed.current = side;
    onPage();
    // scrollLeft grows rightward, toward the start of a right-to-left run.
    const rightward =
      (side === "end") === (getComputedStyle(scroller).direction !== "rtl");
    const step = scroller.clientWidth * PAGE_SHARE;
    scroller.scrollBy({
      left: rightward ? step : -step,
      behavior: reduced ? "auto" : "smooth",
    });
  };
  return (
    <div className="stage-ladder-pager" ref={pagerRef}>
      {edges.start && (
        <span className="stage-ladder-page is-start">
          <IconAction
            label={t("stageLadder.earlier")}
            icon={<ChevronLeft aria-hidden />}
            variant="ghost"
            onClick={() => page("start")}
          />
        </span>
      )}
      {children}
      {edges.end && (
        <span className="stage-ladder-page is-end">
          <IconAction
            label={t("stageLadder.later")}
            icon={<ChevronRight aria-hidden />}
            variant="ghost"
            onClick={() => page("end")}
          />
        </span>
      )}
    </div>
  );
}
