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

/**
 * Whether the line around it builds. Outside a Focus card it never does
 * (undefined). Inside one it is the delay in ms when the card is arriving,
 * and null when the card is already there: then the line builds only once
 * its own rows land late.
 */
export const TimelineBuild = createContext<number | null | undefined>(
  undefined,
);

/**
 * Builds the stage once inside a Focus card: when the card arrives, or when
 * the line's rows land after it (`pending` at first). The axis draws left to
 * right, each thing on it arrives as the line reaches its place, and Today
 * comes last with one soft ring. A zoom after that only fades.
 */
export function useTimelineBuild(
  stage: RefObject<HTMLElement | null>,
  pending: boolean,
  zoom: string,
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
    shownZoom.current = zoom;
    if (motionAllowed() && typeof host.animate === "function") {
      host.animate([{ opacity: 0.4 }, { opacity: 1 }], {
        duration: tokenMs("--dur-state"),
        easing: easeOut(),
      });
    }
  }, [stage, zoom]);
}

// Where the drawing line has reached, as a share of the stage, at a share of
// the draw: an ease-out, fast from the left and slowing toward the right.
// Its inverse says when the line reaches a place.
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

function drawStage(stage: HTMLElement, at: number): void {
  const draw = tokenMs("--dur-draw");
  const move = tokenMs("--dur-move");
  const enter = tokenMs("--dur-enter");
  const ease = easeOut();
  const box = stage.getBoundingClientRect();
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
  each(".standing-timeline-gap, .standing-timeline-overdue", (band) => {
    band.animate([{ opacity: 0 }, { opacity: 1 }], {
      delay: when(span(band)[0]),
      duration: enter,
      easing: ease,
      fill: "backwards",
    });
  });
  each(".standing-timeline-mark, .standing-timeline-marker", (chip) => {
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
  each(".standing-timeline-now, .standing-timeline-today", (today) => {
    today.animate([{ opacity: 0 }, { opacity: 1 }], {
      delay: at + draw,
      duration: move,
      easing: ease,
      fill: "backwards",
    });
  });
  each(".standing-timeline-now", (today) => {
    today.animate(
      [
        { opacity: 0.6, scale: 1 },
        { opacity: 0, scale: 2.6 },
      ],
      {
        pseudoElement: "::before",
        delay: at + draw + move,
        duration: 2 * enter,
        easing: ease,
      },
    );
  });
}

// The words on the line and their leaders, each shown as the line reaches
// where it starts.
const WORDS = [
  ".standing-timeline-tick-label",
  ".standing-timeline-stop-label",
  ".standing-timeline-leader",
  ".standing-timeline-stretch-name",
  ".standing-timeline-break",
  ".standing-timeline-break-label",
].join(", ");

// However many marks the line holds, the last has arrived this long after the
// draw began.
const MARKS_WITHIN = 300;
