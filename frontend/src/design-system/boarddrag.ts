// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type RefObject, useEffect, useEffectEvent } from "react";
import {
  CARD_SELECTOR,
  type Drag,
  landingBox,
  measure,
  retarget,
  scrollEdges,
  type Target,
} from "./boardaim";

/**
 * Carrying a card from one board column to another, drawn by hand rather than
 * by the browser's drag and drop. A native drag shows a faint snapshot and
 * cannot animate the cards around it.
 *
 * Layout is read once, when the card lifts. Every frame after that only writes
 * transforms, so a drag across a full board costs no layout work per move.
 * `useSortableRows` reorders one list in React state on each move; a board
 * carries cards across columns and keeps no order, so it does neither.
 */

/** Where a carried card came to rest: the column and its place in it. */
export type BoardLanding = Readonly<{
  cardId: string;
  stage: string;
  index: number;
}>;

const MOVABLE = "data-movable";
// Past this the press is a drag, not a click. Small enough to feel immediate.
const THRESHOLD_PX = 5;
// A finger has to rest this long before it carries a card; a quicker swipe scrolls.
const TOUCH_HOLD_MS = 280;
const MAX_TILT_DEG = 4;
type Press = { card: HTMLElement; x: number; y: number; touch: number };

export type BoardMotion = Readonly<{ ms: number; easing: string }>;

/** The board's move duration and curve, or none under reduced motion or without the tokens. */
export function boardMotion(board: HTMLElement, reduced: boolean): BoardMotion {
  const style = getComputedStyle(board);
  const ms = Number.parseFloat(style.getPropertyValue("--dur-move"));
  const easing = style.getPropertyValue("--ease-out").trim() || "ease-out";
  return { ms: reduced || !Number.isFinite(ms) ? 0 : ms, easing };
}
/**
 * Lets a reader carry the board's movable cards between columns. `land` must
 * commit the move to the board synchronously: the carried copy is removed in
 * the same frame, so the card is never drawn in two places or none.
 */
export function useBoardDrag(
  board: RefObject<HTMLElement | null>,
  options: Readonly<{
    land: (landing: BoardLanding) => void;
    reduced: boolean;
  }>,
) {
  const read = useEffectEvent(() => options);
  useEffect(() => {
    const el = board.current;
    if (!el) return;
    return attachBoardDrag(el, read);
  }, [board]);
}

function attachBoardDrag(
  board: HTMLElement,
  read: () => Readonly<{
    land: (landing: BoardLanding) => void;
    reduced: boolean;
  }>,
) {
  let press: Press | null = null;
  let drag: Drag | null = null;
  let flying = false;
  // A drag that Escape ended while the button is still down: its release clicks.
  let releasePending = false;

  const begin = (x: number, y: number) => {
    if (!press) return;
    drag = lift(board, press.card, x, y, read().reduced);
    press = null;
    if (!drag) return;
    follow();
    autoScroll();
  };
  const onDown = (event: PointerEvent) => {
    if (drag || flying || event.button !== 0) return;
    if (!(event.target instanceof Element)) return;
    if (event.target.closest("input, textarea, select, [contenteditable]")) {
      return;
    }
    const wrapper = event.target.closest(CARD_SELECTOR);
    const card = wrapper?.firstElementChild;
    if (!wrapper?.hasAttribute(MOVABLE) || !(card instanceof HTMLElement)) {
      return;
    }
    const touch =
      event.pointerType === "touch"
        ? window.setTimeout(
            () => begin(event.clientX, event.clientY),
            TOUCH_HOLD_MS,
          )
        : 0;
    press = { card, x: event.clientX, y: event.clientY, touch };
  };
  const onMove = (event: PointerEvent) => {
    if (press && !drag) {
      const moved = Math.hypot(
        event.clientX - press.x,
        event.clientY - press.y,
      );
      if (moved < THRESHOLD_PX) return;
      // A finger that moves before the hold is scrolling the page.
      if (press.touch) {
        window.clearTimeout(press.touch);
        press = null;
        return;
      }
      begin(press.x, press.y);
    }
    if (!drag) return;
    drag.x = event.clientX;
    drag.y = event.clientY;
    schedule();
  };
  const onUp = (event: PointerEvent) => {
    if (press?.touch) window.clearTimeout(press.touch);
    press = null;
    if (releasePending) swallowNextClick();
    releasePending = false;
    if (!drag) return;
    // A drop can come before the next frame has aimed at where it happened.
    drag.x = event.clientX;
    drag.y = event.clientY;
    follow();
    end(true);
  };
  const onCancel = () => {
    if (press?.touch) window.clearTimeout(press.touch);
    press = null;
    if (drag) end(false);
  };
  const onKey = (event: KeyboardEvent) => {
    if (event.key !== "Escape" || !drag) return;
    event.preventDefault();
    releasePending = true;
    end(false);
  };
  // A link inside a card would start the browser's own drag and end ours.
  const onNativeDrag = (event: DragEvent) => {
    if (
      event.target instanceof Element &&
      event.target.closest(CARD_SELECTOR)
    ) {
      event.preventDefault();
    }
  };
  const onMenu = (event: Event) => {
    if (press?.touch || drag) event.preventDefault();
  };
  // Once a finger carries a card, the page under it must not scroll as well.
  const onTouchMove = (event: TouchEvent) => {
    if (drag) event.preventDefault();
  };

  function schedule() {
    if (drag && !drag.frame) {
      drag.frame = requestAnimationFrame(() => {
        if (!drag) return;
        drag.frame = 0;
        follow();
      });
    }
  }

  function follow() {
    if (!drag) return;
    const settling = carry(drag, read().reduced);
    retarget(drag, board);
    if (settling) schedule();
  }

  function autoScroll() {
    if (!drag) return;
    const moved = scrollEdges(drag, board);
    if (moved) follow();
    drag.scroll = requestAnimationFrame(autoScroll);
  }

  function end(commit: boolean) {
    const done = drag;
    if (!done) return;
    drag = null;
    flying = true;
    cancelAnimationFrame(done.frame);
    cancelAnimationFrame(done.scroll);
    if (!releasePending) swallowNextClick();
    const target = commit ? done.target : null;
    const moves =
      target &&
      !(target.column === done.home && target.index === done.homeIndex);
    const motion = boardMotion(board, read().reduced);
    if (!moves) release(done);
    const goal = moves
      ? landingBox(done, target)
      : done.card.getBoundingClientRect();
    fly(done, goal, motion, () => {
      flying = false;
      finish(done, board, moves ? target : null, read().land);
    });
  }

  board.addEventListener("pointerdown", onDown);
  board.addEventListener("dragstart", onNativeDrag);
  board.addEventListener("contextmenu", onMenu);
  board.addEventListener("touchmove", onTouchMove, { passive: false });
  window.addEventListener("pointermove", onMove);
  window.addEventListener("pointerup", onUp);
  window.addEventListener("pointercancel", onCancel);
  window.addEventListener("keydown", onKey);
  return () => {
    if (drag) end(false);
    board.removeEventListener("pointerdown", onDown);
    board.removeEventListener("dragstart", onNativeDrag);
    board.removeEventListener("contextmenu", onMenu);
    board.removeEventListener("touchmove", onTouchMove);
    window.removeEventListener("pointermove", onMove);
    window.removeEventListener("pointerup", onUp);
    window.removeEventListener("pointercancel", onCancel);
    window.removeEventListener("keydown", onKey);
  };
}

// The press that ended a drag also ends in a click, which would open the card.
function swallowNextClick() {
  const swallow = (event: MouseEvent) => {
    event.preventDefault();
    event.stopPropagation();
  };
  window.addEventListener("click", swallow, { capture: true, once: true });
  window.setTimeout(() =>
    window.removeEventListener("click", swallow, { capture: true }),
  );
}

function lift(
  board: HTMLElement,
  card: HTMLElement,
  x: number,
  y: number,
  reduced: boolean,
): Drag | null {
  const columns = measure(board);
  const home = columns.find((column) => column.el.contains(card));
  const id = card.parentElement?.dataset.boardCard;
  if (!home || !id) return null;
  const box = card.getBoundingClientRect();
  const lift = document.createElement("div");
  lift.className = "board-lift";
  lift.setAttribute("aria-hidden", "true");
  const copy = card.cloneNode(true);
  if (!(copy instanceof HTMLElement)) return null;
  for (const named of copy.querySelectorAll("[id]"))
    named.removeAttribute("id");
  copy.style.width = `${box.width}px`;
  lift.append(copy);
  document.body.append(lift);
  const slot = document.createElement("div");
  slot.className = "board-slot";
  slot.style.height = `${box.height}px`;
  card.classList.add("board-card-carried");
  board.classList.add("board-dragging");
  const drag: Drag = {
    id,
    card,
    lift,
    copy,
    slot,
    width: box.width,
    height: box.height,
    grabX: x - box.left,
    grabY: y - box.top,
    x,
    y,
    lastX: x,
    speed: 0,
    columns,
    scrollLeft0: board.scrollLeft,
    home,
    homeIndex: home.cards.findIndex((slotted) => slotted.id === id),
    target: null,
    frame: 0,
    scroll: 0,
  };
  place(drag);
  // Raised a frame later, so the lift and its shadow ease in from the card.
  requestAnimationFrame(() => {
    if (!reduced) lift.classList.add("board-lift-up");
  });
  return drag;
}

function place(drag: Drag) {
  drag.lift.style.transform = `translate3d(${drag.x - drag.grabX}px, ${drag.y - drag.grabY}px, 0)`;
}

// Moves the copy with the pointer; answers whether its tilt is still easing.
function carry(drag: Drag, reduced: boolean) {
  place(drag);
  drag.speed = drag.speed * 0.7 + (drag.x - drag.lastX) * 0.3;
  drag.lastX = drag.x;
  if (reduced) return false;
  const tilt = Math.max(
    -MAX_TILT_DEG,
    Math.min(MAX_TILT_DEG, drag.speed * 0.35),
  );
  drag.copy.style.setProperty("--board-tilt", `${tilt}deg`);
  return Math.abs(drag.speed) > 0.2;
}
function fly(drag: Drag, goal: DOMRect, motion: BoardMotion, done: () => void) {
  drag.lift.classList.remove("board-lift-up");
  drag.copy.style.setProperty("--board-tilt", "0deg");
  if (!motion.ms) {
    done();
    return;
  }
  drag.lift.style.transition = `transform ${motion.ms}ms ${motion.easing}`;
  drag.lift.style.transform = `translate3d(${goal.left}px, ${goal.top}px, 0)`;
  window.setTimeout(done, motion.ms);
}

// Slides every card back to where layout has it, as the carried card flies home.
function release(drag: Drag) {
  for (const column of drag.columns) {
    column.el.classList.remove("droptarget");
    for (const card of column.cards) card.el.style.transform = "";
  }
  drag.slot.classList.remove("board-slot-on");
}

// The landing commits in the same task the transforms clear, so nothing jumps.
function finish(
  drag: Drag,
  board: HTMLElement,
  target: Target | null,
  land: (landing: BoardLanding) => void,
) {
  board.classList.add("board-still");
  release(drag);
  drag.slot.remove();
  drag.card.classList.remove("board-card-carried");
  board.classList.remove("board-dragging");
  if (target) {
    land({ cardId: drag.id, stage: target.column.stage, index: target.index });
  }
  drag.lift.remove();
  board.getBoundingClientRect();
  board.classList.remove("board-still");
  if (!target) return;
  const landed = board.querySelector(
    `[data-stage="${CSS.escape(target.column.stage)}"] > [data-board-card="${CSS.escape(drag.id)}"] > *`,
  );
  if (!landed) return;
  landed.classList.add("board-card-landed");
  landed.addEventListener(
    "animationend",
    () => landed.classList.remove("board-card-landed"),
    { once: true },
  );
}
