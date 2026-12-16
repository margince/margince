// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2025 kokonutUI
// The pen geometry of kokonutui's "Marker Text" 1.0.0 by Dorian Baffier
// (github.com/kokonut-labs/kokonutui), ported without its React shell.

export type MarkType = "highlight" | "underline" | "circle" | "box";

type Point = readonly [number, number];

const ORIGIN: Point = [0, 0];

/** One line box of a marked phrase, in the root's coordinates. */
export type LineBox = Readonly<{
  left: number;
  top: number;
  right: number;
  bottom: number;
}>;

/** A drawn shape and the pen path whose travel uncovers it. */
export type Ink = Readonly<{
  shape: string;
  pen: string;
  penWidth: number;
  length: number;
  under: boolean;
}>;

/** Deterministic noise, so a resize redraws the same wobble. */
function random(seed: number): () => number {
  let n = seed;
  return () => {
    n += 1;
    const x = Math.sin(n * 12.9898 + seed * 78.233) * 43_758.5453;
    return x - Math.floor(x);
  };
}

export function hash(text: string): number {
  let h = 7;
  for (const char of text) h = (h * 31 + (char.codePointAt(0) ?? 0)) % 1_000_003;
  return h;
}

const r1 = (n: number) => Math.round(n * 10) / 10;

function polyline(points: readonly Point[]): string {
  return points
    .map(([x, y], i) => `${i === 0 ? "M" : "L"}${r1(x)} ${r1(y)}`)
    .join("");
}

function lengthOf(points: readonly Point[]): number {
  let total = 0;
  for (let i = 1; i < points.length; i++) {
    const [x0, y0] = points[i - 1] ?? ORIGIN;
    const [x1, y1] = points[i] ?? ORIGIN;
    total += Math.hypot(x1 - x0, y1 - y0);
  }
  return total;
}

/** A pen stroke as a filled shape: unlike an SVG stroke its width can vary
 *  along the line, which is what reads as ink. */
function outline(points: readonly Point[], widths: readonly number[]): string {
  const left: Point[] = [];
  const right: Point[] = [];
  const last = points.length - 1;
  for (let i = 0; i <= last; i++) {
    const [px, py] = points[Math.max(0, i - 1)] ?? ORIGIN;
    const [nx0, ny0] = points[Math.min(last, i + 1)] ?? ORIGIN;
    const [x, y] = points[i] ?? ORIGIN;
    const len = Math.hypot(nx0 - px, ny0 - py) || 1;
    const half = (widths[i] ?? 0) / 2;
    const nx = (-(ny0 - py) / len) * half;
    const ny = ((nx0 - px) / len) * half;
    left.push([x + nx, y + ny]);
    right.push([x - nx, y - ny]);
  }
  const endCap = r1((widths[last] ?? 0) / 2);
  const startCap = r1((widths[0] ?? 0) / 2);
  const back = right.reverse();
  const [bx, by] = back[0] ?? ORIGIN;
  const [lx, ly] = left[0] ?? ORIGIN;
  return `${polyline(left)}A${endCap} ${endCap} 0 0 0 ${r1(bx)} ${r1(by)}${polyline(back).replace("M", "L")}A${startCap} ${startCap} 0 0 0 ${r1(lx)} ${r1(ly)}Z`;
}

/** The pen lands, presses, then lifts off. */
function pressure(t: number, base: number): number {
  const land = Math.min(1, t / 0.1);
  const lift = Math.min(1, (1 - t) / 0.18);
  return base * (0.45 + 0.55 * Math.sin((land * Math.PI) / 2)) * (0.55 + 0.45 * lift);
}

/** A slow, uneven wave for an edge that should look hand drawn. */
function wobble(rand: () => number, amp: number): (t: number) => number {
  const p1 = rand() * Math.PI * 2;
  const p2 = rand() * Math.PI * 2;
  const f1 = 1 + rand() * 1.5;
  const f2 = 3 + rand() * 3;
  return (t) =>
    amp * (0.7 * Math.sin(t * f1 * Math.PI + p1) + 0.3 * Math.sin(t * f2 * Math.PI + p2));
}

function sample(count: number, at: (t: number) => Point): Point[] {
  const points: Point[] = [];
  for (let i = 0; i <= count; i++) points.push(at(i / count));
  return points;
}

function penStroke(points: readonly Point[], width: number): Ink {
  const widths = points.map((_, i) => pressure(i / (points.length - 1), width));
  return {
    shape: outline(points, widths),
    pen: polyline(points),
    penWidth: width * 4,
    length: lengthOf(points),
    under: false,
  };
}

function highlightStroke(line: LineBox, rand: () => number): Ink {
  const h = line.bottom - line.top;
  const top = wobble(rand, 0.9);
  const bottom = wobble(rand, 0.9);
  // A chisel tip leaves slanted ends, and the stroke drifts a little off level.
  const chisel = h * 0.2;
  const tilt = (rand() - 0.5) * Math.min(3, h * 0.08);
  const x0 = line.left - 3 - rand() * 2;
  const x1 = line.right + 3 + rand() * 3;
  const y0 = line.top + h * 0.08;
  const y1 = line.bottom - h * 0.02;
  const steps = Math.max(6, Math.round((x1 - x0) / 14));
  const edge = (y: number, wave: (t: number) => number, dx: number) =>
    sample(steps, (t) => [x0 + dx + (x1 - x0) * t, y + wave(t) + tilt * (t - 0.5)]);
  const upper = edge(y0, top, chisel * 0.5);
  const lower = edge(y1, bottom, -chisel * 0.5).reverse();
  const mid = (y0 + y1) / 2;
  const pen: Point[] = [
    [x0 - chisel, mid],
    [x1 + chisel, mid + tilt * 0.5],
  ];
  return {
    shape: `${polyline(upper)}${polyline(lower).replace("M", "L")}Z`,
    pen: polyline(pen),
    penWidth: h * 1.8,
    length: lengthOf(pen),
    under: true,
  };
}

function underlineStroke(line: LineBox, rand: () => number, width: number): Ink {
  const h = line.bottom - line.top;
  const bow = (rand() - 0.5) * 3;
  const slope = (rand() - 0.5) * 2.4;
  const wave = wobble(rand, 0.5);
  const x0 = line.left - 2 - rand() * 3;
  const x1 = line.right + 2 + rand() * 4;
  const y = line.bottom + Math.max(1, h * 0.04);
  const steps = Math.max(8, Math.round((x1 - x0) / 6));
  return penStroke(
    sample(steps, (t) => [
      x0 + (x1 - x0) * t,
      y + Math.sin(t * Math.PI) * bow + slope * (t - 0.5) + wave(t),
    ]),
    width,
  );
}

function circleStroke(box: LineBox, rand: () => number, width: number): Ink {
  const h = box.bottom - box.top;
  const cx = (box.left + box.right) / 2;
  const cy = (box.top + box.bottom) / 2;
  const rx = (box.right - box.left) / 2 + Math.min(8, h * 0.4);
  const ry = h / 2 + Math.min(4, h * 0.18);
  const tilt = ((rand() - 0.5) * 6 * Math.PI) / 180;
  const start = -Math.PI * (0.62 + rand() * 0.12);
  // A hand never closes a loop exactly: it runs past the start and drifts outward, so the ends cross.
  const sweep = Math.PI * 2 + 0.45 + rand() * 0.2;
  const drift = 0.05 + rand() * 0.04;
  const wave = wobble(rand, 0.025);
  const steps = Math.max(48, Math.round((rx + ry) / 3));
  return penStroke(
    sample(steps, (t) => {
      const a = start + sweep * t;
      const grow = 1 - drift / 2 + drift * t + wave(t);
      const x = Math.cos(a) * rx * grow;
      const y = Math.sin(a) * ry * grow;
      return [cx + x * Math.cos(tilt) - y * Math.sin(tilt), cy + x * Math.sin(tilt) + y * Math.cos(tilt)];
    }),
    width,
  );
}

/** One continuous stroke round four slightly bowed sides, overshooting the first corner at the end. */
function boxStroke(box: LineBox, rand: () => number, width: number): Ink {
  const h = box.bottom - box.top;
  const padX = Math.min(5, h * 0.3);
  const padY = Math.min(3, h * 0.12);
  const corners: Point[] = [
    [box.left - padX - rand() * 2, box.top - padY + (rand() - 0.5) * 2],
    [box.right + padX + rand() * 2, box.top - padY + (rand() - 0.5) * 2],
    [box.right + padX + (rand() - 0.5) * 2, box.bottom + padY + rand() * 2],
    [box.left - padX + (rand() - 0.5) * 2, box.bottom + padY + rand() * 2],
  ];
  const points: Point[] = [];
  for (let side = 0; side < 4; side++) {
    const [ax, ay] = corners[side] ?? ORIGIN;
    const [bx, by] = corners[(side + 1) % 4] ?? ORIGIN;
    const bow = (rand() - 0.5) * 3;
    const len = Math.hypot(bx - ax, by - ay) || 1;
    const nx = -(by - ay) / len;
    const ny = (bx - ax) / len;
    const steps = Math.max(6, Math.round(len / 8));
    for (let s = side === 0 ? 0 : 1; s <= steps; s++) {
      const t = s / steps;
      const lift = Math.sin(t * Math.PI) * bow;
      points.push([ax + (bx - ax) * t + nx * lift, ay + (by - ay) * t + ny * lift]);
    }
  }
  const [fx, fy] = corners[0] ?? ORIGIN;
  const [sx, sy] = corners[1] ?? ORIGIN;
  const over = 14 / (Math.hypot(sx - fx, sy - fy) || 1);
  points.push([fx + (sx - fx) * over, fy + (sy - fy) * over + 1.5]);
  return penStroke(points, width);
}

/** The ink for one marked phrase, one stroke per line box it covers. */
export function inksFor(type: MarkType, lines: readonly LineBox[], seed: number): Ink[] {
  const rand = random(seed);
  const first = lines[0];
  if (first === undefined) return [];
  const width = Math.min(4.5, Math.max(1.6, (first.bottom - first.top) * 0.085));
  return lines.map((line) => {
    if (type === "highlight") return highlightStroke(line, rand);
    if (type === "underline") return underlineStroke(line, rand, width);
    return type === "circle" ? circleStroke(line, rand, width) : boxStroke(line, rand, width);
  });
}
