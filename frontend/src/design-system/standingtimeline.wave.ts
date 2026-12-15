// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

export type WaveSide = "theirs" | "ours";

export type WavePoint = Readonly<{ side: WaveSide; px: number }>;

/** One side's shape: `crest` is its line, `area` the same line closed down to the axis. */
export type WavePath = Readonly<{ area: string; crest: string }>;

// Every few pixels is enough for a curve that is smooth at any width.
const STEP_PX = 2;

/**
 * The conversation's shape along the line, theirs rising above the axis and
 * ours falling below it. Each mark adds one smooth hill (a Gaussian kernel) at
 * its place, so a busy week stands tall and a silence lies flat. Height is the
 * square root of that sum, so one lone message still shows beside a busy week.
 * Both sides share the scale, so the taller side said more. Nothing is drawn
 * past `endPx`, today: no mark stands there.
 */
export function wavePaths(
  points: readonly WavePoint[],
  canvasPx: number,
  endPx: number,
  axisPx: number,
  heightPx: number,
  sigmaPx?: number,
): Record<WaveSide, WavePath> | undefined {
  const end = Math.min(Math.max(endPx, 0), canvasPx);
  if (points.length === 0 || end <= 0) {
    return undefined;
  }
  // The hill's width follows the canvas, so a phone and a wide screen draw
  // the same shape of the same weeks.
  const sigma = sigmaPx ?? Math.min(Math.max(canvasPx * 0.024, 12), 28);
  const xs: number[] = [];
  for (let x = 0; x < end; x += STEP_PX) {
    xs.push(x);
  }
  xs.push(end);
  const density = (side: WaveSide) =>
    xs.map((x) =>
      points.reduce(
        (sum, point) =>
          point.side === side
            ? sum + Math.exp(-((x - point.px) ** 2) / (2 * sigma * sigma))
            : sum,
        0,
      ),
    );
  const theirs = density("theirs").map(Math.sqrt);
  const ours = density("ours").map(Math.sqrt);
  const peak = Math.max(...theirs, ...ours);
  if (peak <= 0) {
    return undefined;
  }
  const shape = (values: readonly number[], direction: 1 | -1): WavePath => {
    const crest = values
      .map(
        (value, index) =>
          `${index === 0 ? "M" : "L"}${(xs[index] ?? 0).toFixed(1)} ${(axisPx + (direction * value * heightPx) / peak).toFixed(1)}`,
      )
      .join("");
    return { crest, area: `${crest}L${end.toFixed(1)} ${axisPx}L0 ${axisPx}Z` };
  };
  return { theirs: shape(theirs, -1), ours: shape(ours, 1) };
}
