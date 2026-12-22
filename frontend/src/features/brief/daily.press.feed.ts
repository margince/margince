// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { PAGE, type PressInks } from "./daily.press.pen";

const W = 320;
const H = (W * PAGE.height) / PAGE.width;
// Each print pass: when it starts and ends, and how far out the sheet is after it.
const PASSES = [
  [115, 482, 0.216],
  [592, 842, 0.345],
  [943, 1175, 0.464],
  [1330, 1480, 0.541],
  [1680, 1930, 0.679],
  [2035, 2260, 0.805],
] as const;
const DISCHARGE_AT = 2460;
const DISCHARGE_MS = 440;
const FAN_MS = 700;
/** The front page on its own: its passes, its discharge and the fan. */
const FRONT_MS = DISCHARGE_AT + DISCHARGE_MS + FAN_MS;
// The inner pages run off first, faster the more there are.
const INNER_MS = 520;
const INNER_ALL_MS = 3000;
/** How long after the page above it each inner page fans out. */
const FAN_LAG = 110;
/** A pile taller than this shows no further page, so no further one is drawn. */
const PILE = 9;

/** When each part of a run starts: the inner pages, then the front, then the fan. */
function timing(inner: number) {
  const each = inner ? Math.min(INNER_MS, INNER_ALL_MS / inner) : 0;
  const front = each * inner;
  const end = front + FRONT_MS + Math.max(0, inner - 1) * FAN_LAG;
  return { each, front, end };
}

/** How long an edition of this many pages takes to leave the press, in ms. */
export const feedMs = (pages: number): number =>
  timing(Math.min(pages - 1, PILE)).end;

const clamp = (x: number) => Math.max(0, Math.min(x, 1));
const ease = (x: number) => {
  const t = clamp(x);
  return t * t * (3 - 2 * t);
};
const mix = (a: number, b: number, t: number) => a + (b - a) * t;

// The CSS build may shorten six-digit ink tokens to three digits.
function tint(hex: string, alpha: number) {
  const rgb = hex.length === 4 ? hex.replace(/[0-9a-f]/gi, "$&$&") : hex;
  const opacity = Math.round(clamp(alpha) * 255)
    .toString(16)
    .padStart(2, "0");
  return rgb + opacity;
}

/** How far out the sheet is at `ms`, and how much it bows from the last pass. */
function feedAt(ms: number, rest: number) {
  let feed = 0;
  let flex = 0;
  for (const [begin, end, stop] of PASSES) {
    if (ms < begin) break;
    const t = clamp((ms - begin) / (end - begin));
    const ramp = 0.2;
    const done =
      t < ramp
        ? (t * t) / (2 * ramp)
        : t > 1 - ramp
          ? 1 - ramp - (1 - t) ** 2 / (2 * ramp)
          : t - ramp / 2;
    feed = mix(feed, stop, done / (1 - ramp));
    flex += 0.65 * Math.sin(Math.PI * t);
    const lag = (ms - end) / 70;
    if (lag > 0) flex -= 0.4 * Math.sin(lag * 2.4) * Math.exp(-lag);
  }
  const t = clamp((ms - DISCHARGE_AT) / DISCHARGE_MS);
  return {
    feed: mix(feed, rest, ease(t)),
    flex: flex + 0.42 * Math.sin(Math.PI * t),
  };
}

/** The sheet at three times its size, with a faint fibre locked to it. */
function stock(source: HTMLCanvasElement): HTMLCanvasElement {
  const sheet = document.createElement("canvas");
  sheet.width = W * 3;
  sheet.height = Math.round(H * 3);
  const g = sheet.getContext("2d");
  if (!g) return source;
  g.imageSmoothingQuality = "high";
  g.drawImage(source, 0, 0, sheet.width, sheet.height);
  const grain = document.createElement("canvas");
  grain.width = 191;
  grain.height = 173;
  const grainPen = grain.getContext("2d");
  if (!grainPen) return sheet;
  const fibre = grainPen.createImageData(191, 173);
  let seed = 52861;
  for (let at = 0; at < fibre.data.length; at += 4) {
    seed = (seed * 16807) % 2147483647;
    fibre.data[at] = 44;
    fibre.data[at + 1] = 41;
    fibre.data[at + 2] = 29;
    fibre.data[at + 3] = seed % 11;
  }
  grainPen.putImageData(fibre, 0, 0);
  const pattern = g.createPattern(grain, "repeat");
  if (pattern) {
    g.fillStyle = pattern;
    g.fillRect(0, 0, sheet.width, sheet.height);
  }
  return sheet;
}

/** A soft shadow baked once: arched under tension, or flat on the table. */
function shadow(color: string, blur: number, drop: number): HTMLCanvasElement {
  const cast = document.createElement("canvas");
  cast.width = W + 100;
  cast.height = H + 100;
  const g = cast.getContext("2d");
  if (!g) return cast;
  g.shadowColor = color;
  g.shadowBlur = blur;
  g.shadowOffsetY = drop;
  g.shadowOffsetX = 600;
  g.fillRect(50 - 600, 50, W, H);
  return cast;
}

type Stage = Readonly<{
  g: CanvasRenderingContext2D;
  inks: PressInks;
  loose: HTMLCanvasElement;
  flat: HTMLCanvasElement;
}>;

function rim(
  g: CanvasRenderingContext2D,
  box: readonly [number, number, number, number, number],
  fill: string | CanvasGradient,
) {
  const [x, y, w, h, r] = box;
  g.beginPath();
  g.roundRect(x, y, w, h, r);
  g.fillStyle = fill;
  g.fill();
}

function gradient(
  g: CanvasRenderingContext2D,
  y: number,
  h: number,
  stops: readonly string[],
) {
  const fill = g.createLinearGradient(0, y, 0, y + h);
  stops.forEach((color, at) => {
    fill.addColorStop(at / (stops.length - 1), color);
  });
  return fill;
}

/** The press's slot: a chamfered upper edge, an inner shadow and a lip. */
function throat({ g, inks }: Stage) {
  for (let ring = 9; ring > 0; ring--) {
    const d = ring * 1.25;
    rim(
      g,
      [-186 - d, -8 - d, 372 + 2 * d, 11 + 2 * d, 5.5 + d],
      tint(inks.ink, 0.021 * (1 - ring / 10)),
    );
  }
  const { ink, paper } = inks;
  rim(
    g,
    [-188, -10, 376, 16, 8],
    gradient(g, -10, 16, [tint(ink, 0.2), tint(ink, 0.1), paper, paper]),
  );
  rim(
    g,
    [-186.5, -8, 373, 11, 5.5],
    gradient(g, -8, 11, [
      tint(ink, 0.45),
      tint(ink, 0.7),
      tint(ink, 0.62),
      tint(ink, 0.18),
    ]),
  );
  rim(
    g,
    [-185, -6.5, 370, 8.5, 4.25],
    gradient(g, -6.5, 8.5, [ink, ink, ink, tint(ink, 0.8)]),
  );
}

function cast(
  g: CanvasRenderingContext2D,
  from: HTMLCanvasElement,
  alpha: number,
  offset = 0,
) {
  if (alpha <= 0) return;
  g.save();
  g.globalAlpha *= alpha;
  g.drawImage(from, -W / 2 - 50, offset - 50, W + 100, H + 100);
  g.restore();
}

// Bend only the free edge so the type below stays sharp.

function sheet(
  stage: Stage,
  source: HTMLCanvasElement,
  pose: Readonly<{ flex: number; lift: number; lean: number }>,
) {
  const { g, inks } = stage;
  const { flex, lift, lean } = pose;
  cast(g, stage.loose, 0.32 + 0.68 * lift, 2 * flex);
  cast(g, stage.flat, 1 - 0.66 * lift);
  const shoulder = 54;
  const bow = (4.5 + flex * 3.5) * lift;
  const strips = bow > 0.1 ? 40 : 1;
  const edge = (x: number) => bow * (0.84 * x * x - 0.16 + lean * x);
  const outline = new Path2D();
  outline.moveTo(-160, edge(-1));
  outline.quadraticCurveTo(0, -bow, 160, edge(1));
  outline.lineTo(160, H);
  outline.lineTo(-160, H);
  outline.closePath();
  g.save();
  g.clip(outline);
  g.fillStyle = inks.paper;
  g.fillRect(-160, -14, W, H + 14);
  if (strips === 1) g.drawImage(source, -160, 0, W, H);
  else {
    const dx = W / strips;
    for (let at = 0; at < strips; at++) {
      const x = (2 * at) / strips - 1;
      const a = edge(x);
      const b = edge(x + 2 / strips);
      g.save();
      g.translate(x * 160, a);
      g.transform(1, (b - a) / dx, 0, 1 - ((a + b) * 0.5) / shoulder, 0, 0);
      const sx = at * dx * 3;
      g.drawImage(
        source,
        sx,
        0,
        (dx + 0.4) * 3,
        (shoulder + 1) * 3,
        0,
        0,
        dx + 0.4,
        shoulder + 1,
      );
      g.restore();
    }
    const top = shoulder * 3;
    g.drawImage(
      source,
      0,
      top,
      source.width,
      source.height - top,
      -160,
      shoulder,
      W,
      H - shoulder,
    );
  }
  const shade = g.createLinearGradient(-160, 0, 160, 0);
  shade.addColorStop(0, tint(inks.ink, 0.03 + 0.07 * lift));
  shade.addColorStop(0.6, tint(inks.paper, 0));
  shade.addColorStop(1, tint(inks.ink, 0.025 + 0.048 * lift));
  g.fillStyle = shade;
  g.fillRect(-160, -14, W, H + 14);
  if (lift > 0) {
    g.globalAlpha *= lift;
    g.fillStyle = gradient(g, -5, 65 + flex * 12, [
      tint(inks.ink, 0.19),
      tint(inks.paper, 0.31),
      tint(inks.paper, 0.04),
      tint(inks.ink, 0.04),
      tint(inks.ink, 0),
    ]);
    g.fillRect(-160, -10, W, 105);
  }
  g.restore();
  g.strokeStyle = tint(inks.ink, 0.18);
  g.lineWidth = 0.65;
  g.stroke(outline);
}

/** The slot's lip and the shadow the slot throws on the sheet inside it. */
function lip(stage: Stage, feed: number, flex: number) {
  const { g, inks } = stage;
  if (feed > 0 && feed < 1.02) {
    g.save();
    g.globalAlpha = 1 - ease((feed - 0.974) / 0.046);
    const depth = 31 + 6 * flex;
    g.fillStyle = gradient(g, -depth, depth, [
      tint(inks.ink, 0),
      tint(inks.ink, 0.02),
      tint(inks.ink, 0.07),
      tint(inks.ink, 0.19),
      tint(inks.ink, 0.56),
    ]);
    const top = -Math.min(H * feed, depth);
    const bottom = Math.min(0, H * (1 - feed));
    g.fillRect(-160, top, 320, bottom - top);
    g.restore();
  }
  rim(g, [-184, 0, 368, 1.4, 0.7], tint(inks.ink, 0.79));
  rim(g, [-185, 1.7, 370, 1.3, 0.65], inks.paper);
}

type Pose = Readonly<{ feed: number; flex: number; fan: number }>;

/** A printed page at rest on the pile, or fanned out from under the front by `fan`. */
function resting(
  stage: Stage,
  page: HTMLCanvasElement,
  at: Readonly<{ place: number; inner: number; fan: number }>,
) {
  const { g } = stage;
  const { place, inner, fan } = at;
  // One page behind opens to its full angle; more share a wider fan.
  const open = (place / inner) * (1 + 0.16 * (inner - 1));
  // A pile is never square: each page lies a hair off the one under it.
  const askew = (place % 2 ? 1 : -1) * 0.004 * place * (1 - fan);
  g.save();
  g.translate(23 * open * fan, H / 2 + 4 * open * fan);
  g.rotate(0.093 * open * fan + askew);
  g.translate(0, -H / 2);
  sheet(stage, page, { flex: 0, lift: 0, lean: 0 });
  g.restore();
}

/** A page on its way out of the slot, bowed by the feed until it is clear of it. */
function leaving(
  stage: Stage,
  page: HTMLCanvasElement,
  { feed, flex, fan }: Pose,
  turned: Readonly<{ x: number; angle: number }>,
) {
  if (feed <= 0) return;
  const { g } = stage;
  g.save();
  g.translate(turned.x * fan, H / 2);
  g.rotate(turned.angle * fan);
  g.translate(0, -H / 2);
  const lift = (1 - ease((feed - 0.955) / 0.117)) * ease(feed / 0.11);
  sheet(stage, page, { flex, lift, lean: 0.45 + 0.22 * flex });
  g.restore();
}

/** Sizes the canvas to its box at the device's pixel ratio; false while it has no box. */
function fitStage(canvas: HTMLCanvasElement, ratio: number): boolean {
  const w = canvas.clientWidth;
  const h = canvas.clientHeight;
  if (!w || !h) return false;
  const width = Math.round(w * ratio);
  const height = Math.round(h * ratio);
  if (canvas.width !== width) canvas.width = width;
  if (canvas.height !== height) canvas.height = height;
  return true;
}

/**
 * The edition leaving a press slot: the inner pages one after another, the last
 * one first, then the front page pass by pass on top of them, and the whole
 * paper fanned out on the table. Returns a function that draws the frame at
 * `ms`, so the caller owns the clock and can jump to `feedMs`.
 */
export function paperFeed(
  canvas: HTMLCanvasElement,
  inks: PressInks,
  pages: readonly HTMLCanvasElement[],
): (ms: number) => void {
  const g = canvas.getContext("2d");
  const [proof, ...others] = pages;
  if (!g || !proof) return () => {};
  const front = stock(proof);
  const inner = others.slice(0, PILE).map(stock);
  const time = timing(inner.length);
  const stage: Stage = {
    g,
    inks,
    loose: shadow(tint(inks.ink, 0.32), 26, 11),
    flat: shadow(tint(inks.ink, 0.24), 7, 4),
  };
  const ratio = Math.min(2, Math.max(1.5, window.devicePixelRatio || 1));
  const turned = inner.length
    ? { x: -12, angle: -0.047 }
    : { x: 0, angle: -0.018 };
  const spare = Math.max(0, inner.length - 1);
  return (ms) => {
    if (!fitStage(canvas, ratio)) return;
    const w = canvas.clientWidth;
    const h = canvas.clientHeight;
    g.setTransform(ratio, 0, 0, ratio, 0, 0);
    g.clearRect(0, 0, w, h);
    g.imageSmoothingQuality = ms >= time.end ? "high" : "low";
    const zoom = Math.min(w / 410, h / 605);
    const gate = (h + H * zoom) / 2 + 0.054 * h;
    const rest = 1 + (0.054 * h) / (H * zoom);
    const onFront = ms - time.front;
    // How many inner pages lie on the pile, and how far out the next one is.
    const run = time.each ? Math.min(ms / time.each, inner.length) : 0;
    const done = Math.floor(run);
    const part = run - done;
    const moving: Pose =
      onFront < 0
        ? {
            feed: rest * ease(part / 0.9),
            flex: 0.8 * Math.sin(Math.PI * clamp(part / 0.9)),
            fan: 0,
          }
        : { ...feedAt(onFront, rest), fan: 0 };
    const opened = onFront - DISCHARGE_AT - DISCHARGE_MS;
    const fan = ease(opened / FAN_MS);
    const scale = mix(
      zoom,
      Math.min(w / (440 + 26 * spare), h / (536 + 13 * spare)),
      fan,
    );
    const slot = 1 - ease(fan / 0.48);
    const atGate = (draw: () => void) => {
      if (slot <= 0) return;
      g.save();
      g.globalAlpha = slot;
      g.translate(w / 2, gate);
      g.scale(zoom, zoom);
      draw();
      g.restore();
    };
    // Every page stands where its own feed has brought it; at rest that is the pile.
    const onTable = (feed: number, draw: () => void) => {
      g.save();
      g.beginPath();
      g.rect(0, 0, w, gate + (h - gate) * fan);
      g.clip();
      g.translate(w / 2, gate - H * feed * zoom - (H * (scale - zoom)) / 2);
      g.scale(scale, scale);
      draw();
      g.restore();
    };
    atGate(() => throat(stage));
    onTable(rest, () => {
      for (let at = 0; at < done; at++) {
        const place = inner.length - at;
        const page = inner[place - 1];
        if (page)
          resting(stage, page, {
            place,
            inner: inner.length,
            fan: ease((opened - (place - 1) * FAN_LAG) / FAN_MS),
          });
      }
    });
    const next = onFront < 0 ? inner[inner.length - 1 - done] : front;
    if (next)
      onTable(moving.feed, () =>
        leaving(stage, next, { ...moving, fan }, turned),
      );
    atGate(() => lip(stage, moving.feed, moving.flex));
  };
}
