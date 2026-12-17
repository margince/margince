// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId } from "react";
import type { HomeDeals } from "../../lib/homedeals";
import { SCENES, type Scene, type Shape, type Tone } from "./daily.scenes";

type Milestone = NonNullable<HomeDeals["progress"]>[number];

/** Three plates for each kind of milestone; one event keeps its plate. */
const ADVANCED: readonly Scene[] = ["advance", "funicular", "viaduct"];
/** A kind this build does not know draws as a step forward, the plainest of them. */
const SERIES: Partial<Record<Milestone["kind"], readonly Scene[]>> = {
  advanced: ADVANCED,
  qualified: ["flight", "beacon", "post"],
  won: ["bridge", "arch", "cup"],
};

/** Where the morning sun stands behind each scene. */
const SUN: Record<Scene, number> = {
  advance: 70,
  funicular: 47,
  viaduct: 99,
  flight: 86,
  beacon: 66,
  post: 86,
  bridge: 86,
  arch: 85,
  cup: 86,
};

const RAYS = Array.from({ length: 23 }, (_, index) => index);

/** A milestone's plate: the same event always draws the same one of its three. */
export function sceneOf(
  milestone: Pick<Milestone, "kind" | "event_id">,
): Scene {
  const series = SERIES[milestone.kind] ?? ADVANCED;
  let sum = 0;
  for (const char of milestone.event_id) sum = (sum + char.charCodeAt(0)) % 997;
  return series[sum % series.length] ?? "advance";
}

const paint = (tone: Tone | undefined, hatch: string) =>
  tone === undefined
    ? "none"
    : tone === "hatch"
      ? `url(#${hatch})`
      : `var(--art${tone.charAt(0).toUpperCase()}${tone.slice(1)})`;

function ShapeOf({ shape, hatch }: Readonly<{ shape: Shape; hatch: string }>) {
  const style = {
    fill: paint(shape.fill, hatch),
    stroke: paint(shape.stroke, hatch),
    strokeWidth: shape.width,
    strokeLinejoin: shape.join ? ("round" as const) : undefined,
    opacity: shape.opacity,
  };
  if (shape.circle) {
    const [cx, cy, r] = shape.circle;
    return (
      <circle cx={cx} cy={cy} r={r} style={style} transform={shape.transform} />
    );
  }
  if (shape.rect) {
    const [x, y, width, height, rx] = shape.rect;
    return (
      <rect
        x={x}
        y={y}
        width={width}
        height={height}
        rx={rx}
        style={style}
        transform={shape.transform}
      />
    );
  }
  return <path d={shape.d} style={style} transform={shape.transform} />;
}

/**
 * The small engraving beside a milestone: a sun over a scene in two greens and
 * a warm accent. It is a picture and says nothing a reader needs.
 */
export function DailyPlate({ scene }: Readonly<{ scene: Scene }>) {
  const hatch = `daily-hatch-${useId().replace(/:/g, "")}`;
  const sun = SUN[scene];
  return (
    <svg className="daily-win-plate" viewBox="0 0 170 110" aria-hidden="true">
      <defs>
        <pattern
          id={hatch}
          width="4"
          height="4"
          patternUnits="userSpaceOnUse"
          patternTransform="rotate(32)"
        >
          <rect width="4" height="4" style={{ fill: "var(--artMintPale)" }} />
          <path
            d="M0 0V4"
            style={{ stroke: "var(--artDeep)", strokeWidth: 2 }}
          />
        </pattern>
      </defs>
      <g>
        <circle cx={sun} cy="54" r="32" style={{ fill: "var(--artSun)" }} />
        <g style={{ stroke: "var(--artGold)", strokeWidth: 1.3 }}>
          {RAYS.map((ray) => (
            <path
              key={ray}
              transform={`rotate(${ray * 8 - 88} ${sun} 54)`}
              d={`M${sun} 19v-${ray % 2 ? 5 : 10}`}
            />
          ))}
        </g>
      </g>
      {SCENES[scene].map((shape, index) => (
        // biome-ignore lint/suspicious/noArrayIndexKey: a plate's shapes are fixed by position
        <ShapeOf key={index} shape={shape} hatch={hatch} />
      ))}
      <path
        style={{ fill: "var(--artGold)" }}
        d="M23 8q0 11 9 11-9 0-9 11 0-11-9-11 9 0 9-11m118 13q0 8 7 8-7 0-7 8 0-8-7-8 7 0 7-8"
      />
    </svg>
  );
}
