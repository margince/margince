// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type {
  PressColumn,
  PressDay,
  PressEdition,
  PressFront,
} from "./daily.press.edition";
import { flowSections } from "./daily.press.flow";
import {
  BOTTOM,
  LEFT,
  PAGE,
  type Pen,
  type PressFaces,
  type PressInks,
  pen,
  WIDTH,
} from "./daily.press.pen";
import { printPlate } from "./daily.press.plate";
import type { SectionKey } from "./daily.press.words";
import { PLATE } from "./daily.scenes";

/** The nameplate: large on the front page, a running head after it. */
function masthead(p: Pen, ed: PressEdition, front: boolean) {
  const { ink, muted, green } = p.inks;
  p.page();
  p.line(29, LEFT, WIDTH, 1.8, ink);
  p.line(33, LEFT, WIDTH, 0.6, ink);
  p.text(ed.name, PAGE.width / 2, front ? 92 : 63, {
    size: front ? 56 : 25,
    face: "serif",
    max: 495,
    align: "center",
  });
  const y = front ? 111 : 75;
  p.line(y, LEFT, WIDTH, 0.55, ink);
  p.text(ed.date, LEFT, y + 14, { size: 9, color: muted, max: 185 });
  p.text(ed.prepared, PAGE.width / 2, y + 14, {
    size: 9,
    color: muted,
    max: 145,
    align: "center",
  });
  p.text(ed.edition, LEFT + WIDTH, y + 14, {
    size: 9,
    face: "bold",
    color: green,
    max: 185,
    align: "right",
  });
  p.line(y + 21, LEFT, WIDTH, 1, ink);
  p.line(y + 24, LEFT, WIDTH, 0.5, ink);
}

const DAY_HEIGHT = 53;

function weekDay(p: Pen, day: PressDay, x: number, y: number, width: number) {
  const { tint, green, muted } = p.inks;
  if (day.today) p.box(x, y, width, DAY_HEIGHT, tint);
  const left = x + 5;
  const max = width - 10;
  p.text(`${day.weekday} ${day.day}`, left, y + 12, {
    size: 8,
    face: "bold",
    color: day.today ? green : muted,
    max,
  });
  p.text(day.clock ?? "", left, y + 24, { size: 8, face: "bold", max: 40 });
  p.text(day.more ?? "", x + width - 5, y + 24, {
    size: 8,
    color: muted,
    max: 22,
    align: "right",
  });
  p.paragraph(day.title ?? "", left, y + (day.clock ? 35 : 24), {
    size: 8,
    lead: 10,
    rows: 2,
    max,
  });
}

/** The week's meetings, one cell a day, and what the calendar could not say. */
function weekStrip(p: Pen, front: PressFront, y: number): number {
  const width = WIDTH / Math.max(front.days.length, 1);
  front.days.forEach((day, at) => {
    const x = LEFT + at * width;
    if (at > 0) p.box(x, y + 5, 0.55, DAY_HEIGHT - 10, p.inks.rule);
    weekDay(p, day, x, y, width);
  });
  let at = y + DAY_HEIGHT;
  if (front.daysNote) {
    p.text(front.daysNote, LEFT + 5, at + 11, {
      size: 8.4,
      color: p.inks.muted,
    });
    at += 16;
  }
  p.line(at, LEFT, WIDTH, 0.55, p.inks.ink);
  return at;
}

/** The newest milestone, its engraving beside its sentence. */
function milestoneLine(p: Pen, front: PressFront, y: number): number {
  const { milestone } = front;
  if (!milestone) return y;
  const scale = 0.36;
  p.picture(LEFT, y + 5, scale, (g) => printPlate(g, milestone.scene, p.inks));
  const x = LEFT + PLATE.width * scale + 13;
  const max = LEFT + WIDTH - x;
  p.text(`${milestone.name} ${milestone.outcome}`, x, y + 23, {
    size: 15,
    face: "serif",
    max,
  });
  p.text(milestone.proof, x, y + 38, { size: 9, color: p.inks.muted, max });
  p.line(y + 50, LEFT, WIDTH);
  return y + 50;
}

const STORY_WIDTH = 326;
/** The largest size the headline fits in, down to one a long reason is still read at. */
const HEADLINES = [30, 26, 22, 18] as const;

/** The lead story down the left of the page. Returns where it ends. */
function leadStory(p: Pen, front: PressFront, y: number, floor: number) {
  const { muted, green } = p.inks;
  const max = STORY_WIDTH;
  let at = y + 21;
  if (front.label) {
    p.text(front.label, LEFT, at, { size: 8.6, color: muted, max });
    at += 14;
  }
  if (front.kicker) {
    p.text(front.kicker, LEFT, at, {
      size: 10,
      face: "bold",
      color: green,
      max,
    });
    at += 9;
  }
  const size =
    HEADLINES.find(
      (size) =>
        p.wrap(front.headline, { size, face: "serif", max }).length <= 4,
    ) ?? 18;
  at = p.paragraph(front.headline, LEFT, at + size, {
    size,
    lead: size * 1.08,
    rows: 8,
    face: "serif",
    max,
  });
  // The next line starts a headline's lead lower; the words under it are smaller.
  at -= size - 18;
  const notes = front.notes.flatMap((note) => p.wrap(note, { size: 9, max }));
  const room = floor - at - notes.length * 12;
  at = p.paragraph(front.dek, LEFT, at, {
    size: 12,
    lead: 16,
    rows: Math.max(3, Math.floor(room / 16)),
    face: "serif",
    max,
  });
  for (const row of notes) {
    p.text(row, LEFT, at, { size: 9, color: muted, max });
    at += 12;
  }
  return at - 6;
}

/** The tinted box beside the lead: the next meeting, then the lead deal's figures. */
function featureBox(p: Pen, front: PressFront, y: number): number {
  const { tint, green, muted, rule } = p.inks;
  const { feature, facts } = front;
  const x = 387;
  const max = 161;
  const title = { size: 18, face: "serif", max } as const;
  const rows = Math.min(p.wrap(feature.title, title).length, 5);
  const factsAt = y + 47 + rows * 20 + (feature.detail ? 16 : 0);
  const end = factsAt + (facts.length ? 8 + facts.length * 19 : 0);
  p.box(x - 14, y, 189, end - y, tint);
  p.text(feature.label, x, y + 20, {
    size: 8.6,
    face: "bold",
    color: green,
    max,
  });
  p.paragraph(feature.title, x, y + 46, { ...title, lead: 20, rows: 5 });
  p.text(feature.detail, x, factsAt - 10, {
    size: 11,
    face: "bold",
    color: green,
    max,
  });
  facts.forEach(([term, value], at) => {
    const base = factsAt + 13 + at * 19;
    p.line(base - 13, x, max, 0.55, rule);
    p.text(term, x, base, { size: 8.8, color: muted, max: 78 });
    p.text(value, x + max, base, {
      size: 9.4,
      face: "bold",
      max: 80,
      align: "right",
    });
  });
  return end;
}

const COLUMN_WIDTH = 246;
const COLUMN_HEAD = 48;
const ROW = 41;
const RIGHT = 316;
/** The least room under the lead: two rows in each of the four columns. */
const COLUMNS_FLOOR = BOTTOM - 2 * (COLUMN_HEAD + 2 * ROW) - 14;

/** A reference still to be printed: the page a column's section opens on. */
type Turn = Readonly<{ section: SectionKey; x: number; y: number }>;

function column(
  p: Pen,
  col: PressColumn,
  x: number,
  y: number,
  limit: number,
): Turn {
  const { ink, muted } = p.inks;
  const max = COLUMN_WIDTH;
  p.line(y, x, max, 1.1, ink);
  p.text(col.title, x, y + 22, { size: 18, face: "serif", max: max - 60 });
  p.line(y + 30, x, max);
  let at = y + COLUMN_HEAD;
  if (col.rows.length === 0)
    p.paragraph(col.empty, x, at, {
      size: 10,
      lead: 14,
      rows: 3,
      color: muted,
      max,
    });
  const rows = col.rows.slice(0, limit);
  rows.forEach(([title, detail], index) => {
    p.text(title, x, at, { size: 10.7, face: "bold", max });
    p.text(detail, x, at + 14, { size: 9.1, color: muted, max });
    if (index < rows.length - 1) p.line(at + 23, x, max);
    at += ROW;
  });
  return { section: col.section, x: x + max, y: y + 21 };
}

/** Four columns, two over two, sharing the rows that fit by what each pair needs. */
function columns(p: Pen, cols: readonly PressColumn[], y: number): Turn[] {
  const [one, two, three, four] = cols;
  const need = (...pair: (PressColumn | undefined)[]) =>
    Math.max(1, ...pair.map((col) => col?.rows.length ?? 0));
  const slots = Math.floor((BOTTOM - y - 14 - 2 * COLUMN_HEAD) / ROW);
  const upper = need(one, two);
  const lower = need(three, four);
  const top = Math.min(upper, Math.max(Math.ceil(slots / 2), slots - lower));
  const under = y + COLUMN_HEAD + top * ROW + 6;
  const rest = Math.max(1, Math.min(lower, slots - top));
  p.box(297, y, 0.55, under - y + COLUMN_HEAD + rest * ROW - 20, p.inks.rule);
  const turns: Turn[] = [];
  if (one) turns.push(column(p, one, LEFT, y, top));
  if (two) turns.push(column(p, two, RIGHT, y, top));
  if (three) turns.push(column(p, three, LEFT, under, rest));
  if (four) turns.push(column(p, four, RIGHT, under, rest));
  return turns;
}

function frontPage(p: Pen, ed: PressEdition): Turn[] {
  masthead(p, ed, true);
  const { front } = ed;
  const y = milestoneLine(p, front, weekStrip(p, front, 141));
  const story = leadStory(p, front, y, COLUMNS_FLOOR - 14);
  const box = featureBox(p, front, y + 11);
  return columns(p, front.columns, Math.max(story, box) + 15);
}

/** Draws the edition onto A4 canvases, one per page, each with its foot. */
export function drawEdition(
  ed: PressEdition,
  inks: PressInks,
  faces: PressFaces,
): HTMLCanvasElement[] {
  const p = pen(inks, faces);
  const turns = frontPage(p, ed);
  const opens = flowSections(p, ed, () => masthead(p, ed, false));
  p.sheets.forEach((sheet, at) => {
    p.select(sheet);
    if (at === 0)
      for (const { section, x, y } of turns) {
        const page = opens.get(section);
        if (page)
          p.text(ed.turn(page), x, y, {
            size: 9,
            face: "bold",
            color: inks.green,
            max: 56,
            align: "right",
          });
      }
    p.line(793, LEFT, WIDTH, 1.2, inks.ink);
    p.line(796, LEFT, WIDTH, 0.55, inks.ink);
    p.text(ed.foot, LEFT, 812, { size: 9, face: "bold", color: inks.green });
    p.text(`${at + 1} / ${p.sheets.length}`, LEFT + WIDTH, 812, {
      size: 9,
      face: "bold",
      max: 64,
      align: "right",
    });
  });
  return p.sheets;
}
