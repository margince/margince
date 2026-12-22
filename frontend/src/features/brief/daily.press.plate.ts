// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { PressInks } from "./daily.press.pen";
import {
  PLATE,
  RAYS,
  SCENES,
  type Scene,
  type Shape,
  STARS,
  SUN,
  type Tone,
} from "./daily.scenes";

/** The plate's tones in the few inks the paper is printed with. */
const INK: Record<Tone, keyof PressInks> = {
  ink: "ink",
  deep: "green",
  mid: "muted",
  mint: "rule",
  mintPale: "band",
  paper: "paper",
  rust: "green",
  gold: "muted",
  sun: "band",
  light: "paper",
  leaf: "green",
  hatch: "rule",
};

function outline({ d, circle, rect }: Shape): Path2D {
  const path = new Path2D(d);
  if (circle) {
    const [x = 0, y = 0, r = 0] = circle;
    path.arc(x, y, r, 0, 2 * Math.PI);
  }
  if (rect) {
    const [x = 0, y = 0, w = 0, h = 0, r = 0] = rect;
    path.roundRect(x, y, w, h, r);
  }
  return path;
}

function draw(g: CanvasRenderingContext2D, shape: Shape, inks: PressInks) {
  g.save();
  g.globalAlpha = shape.opacity ?? 1;
  if (shape.transform) {
    g.translate(PLATE.width, 0);
    g.scale(-1, 1);
  }
  const path = outline(shape);
  if (shape.fill) {
    g.fillStyle = inks[INK[shape.fill]];
    g.fill(path);
  }
  if (shape.stroke) {
    g.strokeStyle = inks[INK[shape.stroke]];
    g.lineWidth = shape.width ?? 1;
    g.lineJoin = shape.join ? "round" : "miter";
    g.stroke(path);
  }
  g.restore();
}

/** The milestone's engraving, the one the screen shows, in the paper's own inks. */
export function printPlate(
  g: CanvasRenderingContext2D,
  scene: Scene,
  inks: PressInks,
) {
  const sun = SUN[scene];
  draw(g, { circle: [sun, 54, 32], fill: "sun" }, inks);
  for (let ray = 0; ray < RAYS; ray++) {
    g.save();
    g.translate(sun, 54);
    g.rotate(((ray * 8 - 88) * Math.PI) / 180);
    draw(
      g,
      { d: `M0 -35v-${ray % 2 ? 5 : 10}`, stroke: "gold", width: 1.3 },
      inks,
    );
    g.restore();
  }
  for (const shape of SCENES[scene]) draw(g, shape, inks);
  draw(g, { d: STARS, fill: "gold" }, inks);
}
