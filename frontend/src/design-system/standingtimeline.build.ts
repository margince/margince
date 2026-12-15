// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  createContext,
  type RefObject,
  useContext,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { motionAllowed, tokenMs } from "./focuscard.motion";
import { TIMELINE_ZOOMS, type TimelineZoom } from "./standingtimeline.zoom";

/**
 * Whether the line around it builds. Outside a Focus card it never does
 * (undefined). Inside one it is the delay in ms while the card arrives. It is
 * null once the card is there, and the line then builds only when its own
 * rows land late.
 */
export const TimelineBuild = createContext<number | null | undefined>(
  undefined,
);

/**
 * Builds the stage once inside a Focus card: when the card arrives, or when
 * the line's rows land after it (`pending` at first). The axis draws left to
 * right, and each thing on it arrives as the line reaches its place. Today
 * then gives one soft ring. A later zoom moves the contents a short way from
 * where the old span put them, and fades.
 */
export function useTimelineBuild(
  stage: RefObject<HTMLElement | null>,
  pending: boolean,
  zoom: TimelineZoom,
): void {
  const card = useContext(TimelineBuild);
  // Rows not on hand when the line first drew are news when they land.
  const [late] = useState(pending);
  let at: number | undefined;
  if (!pending && card !== undefined) {
    at = late ? 0 : (card ?? undefined);
  }
  const built = useRef(false);
  const shownZoom = useRef(zoom);
  useLayoutEffect(() => {
    const host = stage.current;
    if (built.current || at === undefined || !host) {
      return;
    }
    built.current = true;
    if (motionAllowed() && typeof host.animate === "function") {
      drawStage(host, at);
    }
  }, [stage, at]);
  useLayoutEffect(() => {
    const host = stage.current;
    if (shownZoom.current === zoom || !host) {
      return;
    }
    const wider =
      TIMELINE_ZOOMS.indexOf(zoom) > TIMELINE_ZOOMS.indexOf(shownZoom.current);
    shownZoom.current = zoom;
    if (motionAllowed() && typeof host.animate === "function") {
      host.animate([{ opacity: 0.4 }, { opacity: 1 }], {
        duration: tokenMs("--dur-state"),
        easing: easeOut(),
      });
      rezoomStage(host, wider);
    }
  }, [stage, zoom]);
}

export function useDrawOnce(
  stage: RefObject<HTMLElement | null>,
  ready: boolean,
): void {
  const built = useRef(false);
  useLayoutEffect(() => {
    const host = stage.current;
    if (built.current || !ready || !host) {
      return;
    }
    if (!motionAllowed() || typeof host.animate !== "function") {
      built.current = true;
      return;
    }
    // A width read in this commit can lay the stage out again before paint.
    // The frame callback times the draw by the final places.
    const frame = requestAnimationFrame(() => {
      built.current = true;
      drawStage(host, 0, false);
    });
    return () => cancelAnimationFrame(frame);
  }, [stage, ready]);
}

// Where the drawing line has reached, as a share of the stage, at a share of
// the draw. It eases out: fast from the left, slowing toward the right. Its
// inverse says when the line reaches a place.
function reachedAt(share: number): number {
  return 1 - Math.cbrt(1 - Math.min(Math.max(share, 0), 1));
}

// The curve `reachedAt` inverts, for the wave that draws on the line's clock.
const DRAW = "cubic-bezier(0.33, 1, 0.68, 1)";

function easeOut(): string {
  return getComputedStyle(document.documentElement)
    .getPropertyValue("--ease-out")
    .trim();
}

function drawStage(stage: HTMLElement, at: number, pulse = true): void {
  const draw = tokenMs("--dur-draw");
  const move = tokenMs("--dur-move");
  const enter = tokenMs("--dur-enter");
  const ease = easeOut();
  const box = stage.getBoundingClientRect();
  // A stage not laid out, as in a closed fold, has no places to time the draw by.
  if (box.width === 0) {
    return;
  }
  const span = (node: Element) => {
    const place = node.getBoundingClientRect();
    return [
      (place.left - box.left) / box.width,
      (place.right - box.left) / box.width,
    ] as const;
  };
  const when = (share: number) => at + draw * reachedAt(share);
  const each = (selector: string, play: (node: HTMLElement) => void) =>
    stage.querySelectorAll<HTMLElement>(selector).forEach(play);
  // The spine's runs make one line: each draws while the line crosses it.
  each(".standing-timeline-spine, .standing-timeline-overdue-run", (run) => {
    const [from, to] = span(run);
    run.animate(
      [
        { transform: "scaleX(0)", transformOrigin: "0 50%" },
        { transform: "scaleX(1)", transformOrigin: "0 50%" },
      ],
      {
        delay: when(from),
        duration: Math.max(when(to) - when(from), 1),
        fill: "backwards",
      },
    );
  });
  each(".standing-timeline-wave", (wave) => {
    wave.animate(
      [{ clipPath: "inset(0 100% 0 0)" }, { clipPath: "inset(0)" }],
      { delay: at, duration: draw, easing: DRAW, fill: "backwards" },
    );
  });
  each(".standing-timeline-gap, .standing-timeline-overdue", (line) => {
    line.animate([{ opacity: 0 }, { opacity: 1 }], {
      delay: when(span(line)[0]),
      duration: enter,
      easing: ease,
      fill: "backwards",
    });
  });
  each(MARKS, (chip) => {
    const [from, to] = span(chip);
    chip.animate(
      [
        { opacity: 0, scale: 0.7 },
        { opacity: 1, scale: 1 },
      ],
      {
        delay: Math.min(when((from + to) / 2), at + MARKS_WITHIN),
        duration: move,
        easing: ease,
        fill: "backwards",
      },
    );
  });
  each(WORDS, (word) => {
    word.animate([{ opacity: 0 }, { opacity: 1 }], {
      delay: when(span(word)[0]),
      duration: move,
      easing: ease,
      fill: "backwards",
    });
  });
  const now = stage.querySelector(".standing-timeline-now");
  const landed = now ? when(span(now)[0]) : at + draw;
  each(".standing-timeline-now, .standing-timeline-today", (today) => {
    today.animate([{ opacity: 0 }, { opacity: 1 }], {
      delay: landed,
      duration: move,
      easing: ease,
      fill: "backwards",
    });
  });
  if (!pulse) {
    return;
  }
  each(".standing-timeline-now", (today) => {
    today.animate(
      [
        { opacity: 0.6, scale: 1 },
        { opacity: 0, scale: 2.6 },
      ],
      {
        pseudoElement: "::before",
        delay: landed + move,
        duration: enter,
        easing: ease,
      },
    );
  });
}

// A new zoom starts each thing a share of the way back toward where the old
// span drew it. The change then reads as a zoom about Today. One layout read,
// then transforms only.
function rezoomStage(stage: HTMLElement, wider: boolean): void {
  const box = stage.getBoundingClientRect();
  const now = stage.querySelector(".standing-timeline-now");
  const pivot = now
    ? now.getBoundingClientRect().left - box.left
    : box.width / 2;
  const stretch = wider ? 1 + REZOOM : 1 / (1 + REZOOM);
  const timing = {
    duration: tokenMs("--dur-move"),
    easing: easeOut(),
  };
  const drift = (node: Element) => {
    const place = node.getBoundingClientRect();
    const middle = (place.left + place.right) / 2 - box.left;
    return (middle - pivot) * (stretch - 1);
  };
  const moved = [...stage.querySelectorAll(`${REZOOMED}, ${WORDS}`)].map(
    (node) => [node, drift(node)] as const,
  );
  for (const [node, by] of moved) {
    node.animate(
      [{ translate: `${by.toFixed(1)}px 0` }, { translate: "0 0" }],
      timing,
    );
  }
  stage.querySelectorAll(".standing-timeline-wave").forEach((wave) => {
    wave.animate(
      [
        { transform: `scaleX(${stretch})`, transformOrigin: `${pivot}px 0` },
        { transform: "scaleX(1)", transformOrigin: `${pivot}px 0` },
      ],
      timing,
    );
  });
}

// How far past its new place a zoom starts a thing, as a share of its
// distance from Today. It says which way time moved, and never jumps.
const REZOOM = 0.15;

// The chips and stretch lines that slide with a zoom; the spine and Today hold still.
const REZOOMED = [
  ".standing-timeline-mark",
  ".standing-timeline-marker",
  ".standing-timeline-gap",
  ".standing-timeline-overdue",
].join(", ");

// Each arrives as the line reaches its middle.
const MARKS = [
  ".standing-timeline-mark",
  ".standing-timeline-marker",
  ".standing-timeline-stack",
].join(", ");

// The words on the line and their leaders, each shown as the line reaches
// where it starts.
const WORDS = [
  ".standing-timeline-tick-label",
  ".standing-timeline-stop-label",
  ".standing-timeline-leader",
  ".standing-timeline-stop-tick",
  ".standing-timeline-stretch-name",
  ".standing-timeline-break",
  ".standing-timeline-break-label",
  ".standing-timeline-day-name",
].join(", ");

// However many marks the line holds, the last has arrived this long after the
// draw began.
const MARKS_WITHIN = 300;
