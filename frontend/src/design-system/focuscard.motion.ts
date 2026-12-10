// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type RefObject, useEffect, useLayoutEffect, useState } from "react";
import { useRoute } from "../lib/router";
import { ends, settled } from "./presence";

// The records whose card has played its reveal on this page load. A card that
// mounts again from the cache (a tab, the way back) is not news.
const revealed = new Set<string>();
// When a record's skeleton first painted its bones: the reveal crossfades from
// them only if the reader saw them.
const bonesAt = new Map<string, number>();

/** Whether the reader has not asked for less motion. False without a window. */
export function motionAllowed(): boolean {
  return (
    typeof matchMedia === "function" &&
    matchMedia("(prefers-reduced-motion: no-preference)").matches
  );
}

/** A motion token in milliseconds, read where it is defined: tokens.css. */
export function tokenMs(name: string): number {
  const value = getComputedStyle(document.documentElement).getPropertyValue(
    name,
  );
  const ms = Number.parseFloat(value);
  if (!Number.isFinite(ms)) {
    return 0;
  }
  return value.trim().endsWith("ms") ? ms : ms * 1000;
}

/** The record the routed screen shows, as one key; undefined off a record. */
export function useRecordKey(): string | undefined {
  const route = useRoute();
  return route.id ? `${route.screen}/${route.id}` : undefined;
}

/** Notes that a record's skeleton is on screen, for the reveal after it. */
export function useBonesShown(key: string | undefined): void {
  useLayoutEffect(() => {
    if (key !== undefined && !bonesAt.has(key)) {
      bonesAt.set(key, performance.now());
    }
  }, [key]);
}

export type Reveal = Readonly<{
  revealing: boolean;
  // The skeleton the reader saw fades out over the arriving card.
  ghost: boolean;
  // When the timeline starts to build, once its band has begun to arrive;
  // null when the card did not arrive. It holds after the reveal ends, so
  // the line under it is not drawn again for the change.
  buildAt: number | null;
}>;

const STILL: Reveal = { revealing: false, ghost: false, buildAt: null };

/**
 * The card's first sight of its record: the light comes on and the contents
 * arrive in reading order, once per record per page load. It ends when every
 * animation it started inside `card` has, so no duration is restated here.
 */
export function useFirstReveal(card: RefObject<HTMLElement | null>): Reveal {
  const key = useRecordKey();
  const [reveal, setReveal] = useState<Reveal>(() => {
    if (key === undefined || revealed.has(key) || !motionAllowed()) {
      return STILL;
    }
    const shown = bonesAt.get(key);
    // The bones wait --dur-state and fade in over --dur-enter
    // (focuscard.skeleton.css); a ghost of bones not yet whole would flash them.
    const bonesWhole = tokenMs("--dur-state") + tokenMs("--dur-enter");
    return {
      revealing: true,
      ghost: shown !== undefined && performance.now() - shown >= bonesWhole,
      // The timeline is the eighth block to arrive; it builds two steps later.
      buildAt: 9 * tokenMs("--stagger-enter"),
    };
  });
  useLayoutEffect(() => {
    if (key !== undefined) {
      revealed.add(key);
      bonesAt.delete(key);
    }
  }, [key]);
  useEffect(() => {
    if (!reveal.revealing) {
      return;
    }
    const running = (
      card.current?.getAnimations?.({ subtree: true }) ?? []
    ).filter(ends);
    let live = true;
    void Promise.all(running.map(settled)).then(() => {
      if (live) {
        setReveal((arrived) => ({
          ...arrived,
          revealing: false,
          ghost: false,
        }));
      }
    });
    return () => {
      live = false;
    };
  }, [reveal.revealing, card]);
  return reveal;
}

/**
 * The card's light follows a fine pointer through two custom properties on
 * `light`, written once a frame. They ease toward the pointer unless the
 * reader asked for less motion. Nothing re-renders and nothing is laid out.
 */
export function usePointerLight(
  card: RefObject<HTMLElement | null>,
  light: RefObject<HTMLElement | null>,
): void {
  useEffect(() => {
    const host = card.current;
    const layer = light.current;
    if (
      !host ||
      !layer ||
      typeof matchMedia !== "function" ||
      !matchMedia("(hover: hover) and (pointer: fine)").matches
    ) {
      return;
    }
    const follow = motionAllowed() ? FOLLOW : 1;
    const at = { x: 0, y: 0 };
    const goal = { x: 0, y: 0 };
    let frame = 0;
    const paint = () => {
      at.x += (goal.x - at.x) * follow;
      at.y += (goal.y - at.y) * follow;
      layer.style.setProperty("--focus-light-x", `${at.x.toFixed(1)}px`);
      layer.style.setProperty("--focus-light-y", `${at.y.toFixed(1)}px`);
      const settledHere =
        Math.abs(goal.x - at.x) < 0.5 && Math.abs(goal.y - at.y) < 0.5;
      frame = settledHere ? 0 : requestAnimationFrame(paint);
    };
    const aim = (event: PointerEvent, jump: boolean) => {
      if (event.pointerType !== "mouse") {
        return;
      }
      const box = host.getBoundingClientRect();
      goal.x = event.clientX - box.left;
      goal.y = event.clientY - box.top;
      if (jump) {
        at.x = goal.x;
        at.y = goal.y;
      }
      frame ||= requestAnimationFrame(paint);
    };
    const enter = (event: PointerEvent) => aim(event, true);
    const move = (event: PointerEvent) => aim(event, false);
    host.addEventListener("pointerenter", enter, { passive: true });
    host.addEventListener("pointermove", move, { passive: true });
    return () => {
      host.removeEventListener("pointerenter", enter);
      host.removeEventListener("pointermove", move);
      cancelAnimationFrame(frame);
    };
  }, [card, light]);
}

// The share of the way to the pointer the light covers each frame. It trails
// by a few frames, which reads as weight, never as lag.
const FOLLOW = 0.35;
