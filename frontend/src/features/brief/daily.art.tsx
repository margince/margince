// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId } from "react";
import type { HomeDeals } from "../../lib/homedeals";

type Milestone = NonNullable<HomeDeals["progress"]>[number];

/** The plate's inks. Each names a `--art*` token, so dark mode prints the same plate in its own inks. */
type Tone =
  | "ink"
  | "deep"
  | "mid"
  | "mint"
  | "mintPale"
  | "paper"
  | "rust"
  | "gold"
  | "sun"
  | "light"
  | "leaf"
  | "hatch";

type Shape = Readonly<{
  d?: string;
  rect?: readonly number[];
  circle?: readonly number[];
  fill?: Tone;
  stroke?: Tone;
  width?: number;
  join?: boolean;
  opacity?: number;
  transform?: string;
}>;

/** Three plates for each kind of milestone; one event keeps its plate. */
const ADVANCED: readonly Scene[] = ["advance", "funicular", "viaduct"];
/** A kind this build does not know draws as a step forward, the plainest of them. */
const SERIES: Partial<Record<Milestone["kind"], readonly Scene[]>> = {
  advanced: ADVANCED,
  qualified: ["flight", "beacon", "post"],
  won: ["bridge", "arch", "cup"],
};

type Scene =
  | "advance"
  | "funicular"
  | "viaduct"
  | "flight"
  | "beacon"
  | "post"
  | "bridge"
  | "arch"
  | "cup";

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

const SCENES: Record<Scene, readonly Shape[]> = {
  advance: [
    {
      d: "M15 48h28m-21 4h15m92-13h25m-20 5h27M39 26q5-1 9 4 2-6 8-6m-31 9q4-1 6 3 1-4 6-4",
      stroke: "mid",
      width: 1.4,
    },
    {
      d: "M105 47C97 37 89 31 89 21a20 19 0 1 1 40 0c0 10-8 16-16 26z",
      fill: "paper",
      stroke: "ink",
      width: 1.8,
      join: true,
    },
    {
      d: "M106 47C95 25 92 11 109 2 101 14 106 34 109 47M113 47C121 29 130 13 109 2c9 8 4 34 1 45",
      fill: "deep",
      stroke: "ink",
      width: 1,
      join: true,
    },
    {
      d: "M105 48l2 7h5l2-7zm-9-12q13 4 26 0",
      fill: "ink",
      stroke: "ink",
      width: 1.8,
      join: true,
    },
    {
      d: "M5 92V73h10v-8l9-6 9 6v6h22V49l6-6 6 6v18h12V56h9v13h12v6h38V59h14v14h10v19",
      fill: "hatch",
    },
    {
      d: "M10 94V84l12-10 13 9v-9l9-7 9 7v7h18l12-10 14 10h17V70l9-5v-9l6-14 6 14v11l10 7v12l7-5 11 8v5",
      fill: "ink",
    },
    {
      d: "M22 77v17H10v-9zm13 0 9-7v24h-9zm36 6 12-9v24H71zm45-12 11-6v29h-11zm9-14h8v6h-8z",
      fill: "paper",
    },
    {
      d: "M16 85v5m23-13v5m0 3v5m37-7v5m44-15v5m0 4v6M5 94h160M21 99h57m13 0h57m-94 5h59",
      stroke: "ink",
      width: 2,
    },
    {
      d: "M28 85v4m21-12v5m8 5h10m21 0h6m42-8v6m4-6v6",
      stroke: "light",
      width: 2,
    },
  ],
  funicular: [
    { d: "M3 91l30-42 16 14 16-23 37 41 33-37 31 47z", fill: "mint" },
    { d: "M44 92l60-59 25 28 8-7 30 38z", fill: "hatch" },
    { d: "M80 57l24-24 19 21-14-6-5 9-6-10z", fill: "paper" },
    { d: "M6 48L161 5M8 52L163 9", stroke: "ink", width: 1.7 },
    { d: "M56 36l25-7m-12 3v16", stroke: "ink", width: 3.5, join: true },
    {
      d: "M47 47l31-4 13 6 2 23-13 7-35-4-1-20z",
      fill: "paper",
      stroke: "ink",
      width: 2,
      join: true,
    },
    {
      d: "M79 44l12 5 2 23-13 7z",
      fill: "deep",
      stroke: "ink",
      width: 2,
      join: true,
    },
    {
      d: "M45 65l35 1v13l-35-4z",
      fill: "rust",
      stroke: "ink",
      width: 2,
      join: true,
    },
    {
      d: "M51 52l9-1v9h-9zm14-1 9-1v10h-9z",
      fill: "ink",
      stroke: "ink",
      width: 2,
      join: true,
    },
    { d: "M84 53l3 1v7l-3 1z", fill: "light" },
    { d: "M4 94l21-12 23 6 19 3 29-6 33-10 37-5v24z", fill: "deep" },
    {
      d: "M6 91l9-23 9 23m-7 0 12-32 12 32m69-5 9-24 9 24m10 2 13-37 13 37",
      fill: "ink",
    },
    { d: "M5 94h160M24 99h41m10 0h65", stroke: "ink", width: 2 },
  ],
  viaduct: [
    { d: "M4 77l19-24 31 18 15-18 33 20 30-28 34 29v17H4z", fill: "hatch" },
    {
      d: "M12 94V60h146v34h-9V82a13 13 0 0 0-26 0v12h-8V82a13 13 0 0 0-26 0v12h-8V82a13 13 0 0 0-26 0v12h-8V82a13 13 0 0 0-26 0v12z",
      fill: "ink",
    },
    { d: "M9 62h152M6 94h158m-138 5h103m-72 5h49", stroke: "ink", width: 2 },
    { d: "M10 66h150", stroke: "sun", width: 2 },
    {
      d: "M23 58V40h75q19 0 34 12l6 6z",
      fill: "paper",
      stroke: "ink",
      width: 2,
      join: true,
    },
    { d: "M25 53h102l7 4H25z", fill: "rust" },
    { d: "M28 44h68v6H28zM102 43q15 1 23 7h-19z", fill: "ink" },
    { d: "M37 43v9m10-9v9m10-9v9m15-9v9m10-9v9", stroke: "paper", width: 2 },
    { d: "M64 40v18m-6-18 9-6-12-5h19", stroke: "ink", width: 1.7 },
    {
      d: "M6 44h12M1 50h17M9 56h8M118 28q4-2 9 3 2-6 8-6m3 12q4-1 7 3 2-5 7-5",
      stroke: "deep",
      width: 1.6,
    },
  ],
  flight: [
    { d: "M6 87c50 0 53-65 17-45-18 13 23 46 66-2", stroke: "ink", width: 2 },
    { d: "M38 41L151 12 98 93 75 60z", fill: "paper", stroke: "ink", width: 2 },
    { d: "M151 12L68 52l-5 33 27-23z", fill: "deep" },
    { d: "M63 85l17-28 71-45-66 55z", fill: "hatch" },
    { d: "M151 12L80 57l18 36z", fill: "mid" },
    { d: "M90 48l51-29", stroke: "paper", width: 2 },
  ],
  beacon: [
    {
      d: "M20 77L146 77m-135 5h149m-137 6h47m69 0h18M20 94h22m15 0h88m-65 6h39",
      stroke: "mid",
      width: 1.8,
    },
    { d: "M103 26L7 16v28l96-13z", fill: "light", opacity: 0.85 },
    {
      d: "M63 88l17-12 10 1 12-10 38 7 18 14z",
      fill: "hatch",
      stroke: "ink",
      width: 1.7,
    },
    {
      d: "M102 35h15l6 43H95z",
      fill: "paper",
      stroke: "ink",
      width: 2,
      join: true,
    },
    {
      d: "M100 46l18-6 2 10-22 7zm-3 22 24-8 1 9-26 8z",
      fill: "deep",
      stroke: "ink",
      width: 2,
      join: true,
    },
    {
      d: "M94 34h31v4H94zm6-12 9-9 11 9zm9-9V6",
      fill: "ink",
      stroke: "ink",
      width: 2,
      join: true,
    },
    {
      d: "M103 23h13v11h-13z",
      fill: "sun",
      stroke: "ink",
      width: 2,
      join: true,
    },
    {
      d: "M119 76V62l10-7 11 7v16z",
      fill: "paper",
      stroke: "ink",
      width: 2,
      join: true,
    },
    {
      d: "M117 63l12-11 14 11z",
      fill: "rust",
      stroke: "ink",
      width: 2,
      join: true,
    },
    {
      d: "M126 77v-9h5v10M6 90l14-6 24 6m42-6 18-6 20 1 26 10H56z",
      fill: "ink",
    },
    {
      d: "M24 58q7-3 13 4 4-9 13-9m-4-8q5-2 9 3 3-6 9-6",
      stroke: "ink",
      width: 2,
    },
  ],
  post: [
    {
      d: "M60 47C39 47 24 35 5 21q0 13 13 22l-8-1q4 12 19 15l-7 2q8 12 37 10m51-22q30 0 55-26 0 13-13 22l8-1q-4 12-19 15l7 2q-8 12-37 10",
      fill: "paper",
      stroke: "ink",
      width: 2,
      join: true,
    },
    {
      d: "M18 43q16 11 37 12M29 57l24 5m99-19q-16 11-37 12m26 2-24 5",
      stroke: "ink",
      width: 2,
      join: true,
    },
    {
      rect: [48, 37, 74, 47, 2],
      fill: "paper",
      stroke: "ink",
      width: 2,
      join: true,
    },
    {
      d: "M49 83l36-28 36 28z",
      fill: "hatch",
      stroke: "ink",
      width: 2,
      join: true,
    },
    {
      d: "M49 38l36 28 36-28z",
      fill: "paper",
      stroke: "ink",
      width: 2,
      join: true,
    },
    { circle: [85, 63, 8], fill: "rust", stroke: "ink", width: 2, join: true },
    { d: "M81 63l3 3 5-6", stroke: "paper", width: 2, join: true },
    { d: "M31 91h108M47 96h33m5 0h34m-55 5h42", stroke: "deep", width: 1.8 },
  ],
  bridge: [
    {
      d: "M12 82V53h10v12h7V45h12v37m71-4V40h10v15h9V32h10v26h10V45h6v36",
      fill: "mint",
    },
    { d: "M8 81h154v7H8zm31-47h7v56h-7zm85 0h7v56h-7z", fill: "ink" },
    {
      d: "M8 67Q25 63 42 36Q85 101 128 36Q143 61 162 66",
      stroke: "ink",
      width: 2.5,
    },
    {
      d: "M16 65v16m9-21v21m8-30v30m18-33v33m8-25v25m9-18v18m9-14v14m8-13v13m8-14v14m9-18v18m9-25v25m8-33v33m18-30v30m8-22v22m8-16v16",
      stroke: "ink",
      width: 1.2,
    },
    { d: "M25 92h116m-95 5h83m-64 5h34", stroke: "mid", width: 1.8 },
    { d: "M8 78h154", stroke: "gold", width: 2 },
    {
      d: "M66 42q5-2 9 4 2-7 8-7m3-10q4-1 7 3 3-5 7-4",
      stroke: "deep",
      width: 2,
    },
  ],
  arch: [
    { d: "M5 92V64h10v-8h9v6h17v30m85 0V57h10V45h11v22h16v25", fill: "hatch" },
    {
      d: "M37 91V29h96v62h-28V67a20 20 0 0 0-40 0v24z",
      fill: "paper",
      stroke: "ink",
      width: 2,
    },
    {
      d: "M37 34h96V21H37zm-4-13h104v-5H33zM31 39h108v-5H31z",
      fill: "ink",
      stroke: "ink",
      width: 2,
    },
    { d: "M39 24h92v7H39z", fill: "hatch", stroke: "ink", width: 2 },
    {
      d: "M41 44h14v39H41zm74 0h14v39h-14z",
      fill: "hatch",
      stroke: "ink",
      width: 2,
    },
    {
      d: "M34 91v-6h31v6zm71 0v-6h31v6zM59 83V67a26 26 0 0 1 52 0v16",
      stroke: "ink",
      width: 2,
    },
    { d: "M79 40h12l-3 12h-6z", fill: "gold", stroke: "ink", width: 2 },
    { d: "M72 91l13-21 14 21M6 91h158v3H6", fill: "ink" },
    { d: "M19 98h132m-111 5h91", stroke: "ink", width: 2 },
    {
      d: "M10 36q5-1 9 4 2-7 8-7m106-21q5-2 10 3 4-7 11-6",
      stroke: "ink",
      width: 2,
    },
  ],
  cup: [
    {
      d: "M56 29H36q0 21 34 30m43-30h21q0 21-34 30",
      stroke: "ink",
      width: 5,
      join: true,
    },
    {
      d: "M55 22q2 39 26 45v12l-13 6h34l-13-6V67q24-6 26-45z",
      fill: "paper",
      stroke: "ink",
      width: 2.5,
      join: true,
    },
    { d: "M86 22h27q-5 39-27 43z", fill: "hatch" },
    {
      d: "M53 18h64v6H53zm10 66h44v8H63z",
      fill: "deep",
      stroke: "ink",
      width: 2.5,
      join: true,
    },
    {
      d: "M85 32l4 8 9 1-7 7 2 9-8-5-8 5 2-9-7-7 9-1z",
      fill: "sun",
      stroke: "ink",
      width: 1.6,
      join: true,
    },
    {
      d: "M52 89Q20 80 17 41",
      stroke: "deep",
      width: 2,
      transform: "translate(0 0) scale(1 1)",
    },
    {
      d: "M18 56Q6 52 8 34q11 7 10 22m4 13Q8 66 5 51q16 4 17 18m11 12Q16 82 11 69q16-1 22 12m14 7Q30 95 23 85q12-5 24 3M20 63q-1-16 9-20 1 11-9 20m8 11q-3-15 6-18 4 10-6 18m14 11q-10-13-3-21 9 6 3 21m13 4q-11-9-8-17 12 6 8 17",
      fill: "deep",
      transform: "translate(0 0) scale(1 1)",
    },
    {
      d: "M52 89Q20 80 17 41",
      stroke: "deep",
      width: 2,
      transform: "translate(170 0) scale(-1 1)",
    },
    {
      d: "M18 56Q6 52 8 34q11 7 10 22m4 13Q8 66 5 51q16 4 17 18m11 12Q16 82 11 69q16-1 22 12m14 7Q30 95 23 85q12-5 24 3M20 63q-1-16 9-20 1 11-9 20m8 11q-3-15 6-18 4 10-6 18m14 11q-10-13-3-21 9 6 3 21m13 4q-11-9-8-17 12 6 8 17",
      fill: "deep",
      transform: "translate(170 0) scale(-1 1)",
    },
    { d: "M16 94h138m-103 5h68", stroke: "ink", width: 2 },
  ],
};
