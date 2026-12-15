// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type Dispatch,
  type RefObject,
  type SetStateAction,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { type WavePoint, wavePaths } from "./standingtimeline.wave";

// Mirrors the stage geometry that standingtimeline.css sets.
const STAGE_PX = 132;
const AXIS_PX = 66;
const WAVE_PX = 30;

// For the eye only: every point is also a control.
export function Wave({
  points,
  canvasPx,
  endPx,
  sigmaPx,
}: Readonly<{
  points: readonly WavePoint[];
  canvasPx: number;
  endPx: number;
  sigmaPx?: number;
}>) {
  // A fragment id may not carry the colons useId writes.
  const id = useId().replace(/[^\w-]/g, "");
  const paths = wavePaths(points, canvasPx, endPx, AXIS_PX, WAVE_PX, sigmaPx);
  if (!paths) {
    return null;
  }
  const sides = (["theirs", "ours"] as const).filter((side) =>
    points.some((point) => point.side === side),
  );
  return (
    <svg
      className="standing-timeline-wave"
      viewBox={`0 0 ${canvasPx} ${STAGE_PX}`}
      preserveAspectRatio="none"
      aria-hidden="true"
    >
      {sides.map((side) => (
        <g key={side} data-side={side}>
          <linearGradient
            id={`${id}-${side}`}
            x1="0"
            x2="0"
            y1={side === "theirs" ? "0" : "1"}
            y2={side === "theirs" ? "1" : "0"}
          >
            <stop offset="0" className="standing-timeline-wave-top" />
            <stop offset="1" className="standing-timeline-wave-base" />
          </linearGradient>
          <path d={paths[side].area} fill={`url(#${id}-${side})`} />
          <path
            className="standing-timeline-wave-crest"
            d={paths[side].crest}
          />
        </g>
      ))}
    </svg>
  );
}

// Where nothing lays the node out (a closed fold, a test DOM), this width stands in.
export const STAND_IN_PX = 760;

// Null until laid out. Read after every commit, before paint, so a node that
// mounts late or a neighbour that takes room never draws at a stale width.
export function useWidth(target: RefObject<HTMLElement | null>): number | null {
  const [width, setWidth] = useState<number | null>(null);
  const watched =
    useRef<Readonly<{ node: HTMLElement; stop: () => void }>>(undefined);
  useLayoutEffect(() => {
    const node = target.current;
    if (!node) {
      return;
    }
    measure(node, setWidth);
    if (watched.current?.node !== node) {
      watched.current?.stop();
      watched.current = { node, stop: onResize(node, setWidth) };
    }
  });
  useLayoutEffect(
    () => () => {
      watched.current?.stop();
      watched.current = undefined;
    },
    [],
  );
  return width;
}

// The width as laid out now, read in the layout effect so the first paint
// already has it. A node not yet laid out keeps what it showed, else the stand-in.
function measure(
  node: HTMLElement,
  set: Dispatch<SetStateAction<number | null>>,
) {
  const laidOut = node.getBoundingClientRect().width;
  set((shown) => (laidOut > 0 ? laidOut : (shown ?? STAND_IN_PX)));
}

function onResize(node: HTMLElement, resized: (px: number) => void) {
  if (typeof ResizeObserver === "undefined") {
    return () => undefined;
  }
  const observer = new ResizeObserver(([entry]) => {
    if (entry && entry.contentRect.width > 0) {
      resized(entry.contentRect.width);
    }
  });
  observer.observe(node);
  return () => observer.disconnect();
}
