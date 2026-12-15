// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type RefObject, useId, useLayoutEffect, useState } from "react";
import { type WavePoint, wavePaths } from "./standingtimeline.wave";

// The stage's own geometry, which standingtimeline.css sets: its height, the
// axis between the lanes, and how far a side's hill may reach toward its chips.
const STAGE_PX = 132;
const AXIS_PX = 66;
const WAVE_PX = 30;

// For the eye only: every point is also a control, so the wave says nothing
// a reader cannot reach.
export function Wave({
  points,
  canvasPx,
  endPx,
  sigmaPx,
}: Readonly<{
  points: readonly WavePoint[];
  canvasPx: number;
  endPx: number;
  // How wide one point's hill is; absent, it follows the canvas.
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

// Stops and chips are measured against the room they have, so the line keeps
// its box's width; 760px stands in until the first layout.
export function useWidth(target: RefObject<HTMLDivElement | null>): number {
  const [width, setWidth] = useState(760);
  useLayoutEffect(() => {
    const node = target.current;
    if (!node || typeof ResizeObserver === "undefined") {
      return;
    }
    const observer = new ResizeObserver(([entry]) => {
      if (entry && entry.contentRect.width > 0) {
        setWidth(entry.contentRect.width);
      }
    });
    observer.observe(node);
    return () => observer.disconnect();
  }, [target]);
  return width;
}
