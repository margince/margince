// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { PressEdition } from "./daily.press.edition";
import {
  BOTTOM,
  LEFT,
  type Pen,
  type TextStyle,
  WIDTH,
} from "./daily.press.pen";
import type {
  PressGroup,
  PressSection,
  PressStory,
  SectionKey,
} from "./daily.press.words";

const GUTTER = 25;
const COLUMN = (WIDTH - GUTTER) / 2;
/** Where the first line of an inner page stands, under its running head. */
const TOP = 117;
/** A story up to this tall is never broken over two columns. */
const WHOLE = 190;
/** The room a long section wants under its head; with less it opens a new page. */
const OPENING = 88;
/** How tall a section's own head is. */
const HEAD = 38;

/** One set line: how far it stands under the line before it, and what it draws there. */
type Line = Readonly<{
  drop: number;
  draw: (x: number, y: number) => void;
}>;

/**
 * Lines that stay together. `air` is the space above them, dropped at a
 * column's head, where `again` repeats the title of the group they go on with.
 */
type Block = Readonly<{
  air: number;
  lines: readonly Line[];
  again: readonly Line[];
  ruled: boolean;
}>;

const tall = (lines: readonly Line[]) =>
  lines.reduce((sum, line) => sum + line.drop, 0);

/** The setting of each part of a story, and the space between its lines. */
type Setting = TextStyle & Readonly<{ lead: number; before?: number }>;

function setter(p: Pen, max: number) {
  const { muted, green, ink } = p.inks;
  const rows = (words: string | undefined, style: Setting): Line[] =>
    p.wrap(words ?? "", { max, ...style }).map((row, at) => ({
      drop: style.lead + (at === 0 ? (style.before ?? 0) : 0),
      draw: (x, y) => p.text(row, x, y, { max, ...style }),
    }));
  /** A title with its figure set against the right edge of the first line. */
  const headed = (
    title: string,
    aside: string | undefined,
    style: Setting,
    figure: TextStyle,
  ): Line[] => {
    if (!aside) return rows(title, style);
    const room = p.width(aside, { ...figure, max: max * 0.55 });
    const [first, ...rest] = rows(title, { ...style, max: max - room - 10 });
    if (!first) return rows(aside, style);
    return [
      {
        drop: first.drop,
        draw: (x, y) => {
          first.draw(x, y);
          p.text(aside, x + max, y, {
            ...figure,
            max: max * 0.55,
            align: "right",
          });
        },
      },
      ...rest,
    ];
  };
  const story = (item: PressStory): Line[] => [
    ...headed(
      item.title,
      item.aside,
      { size: 10.6, face: "bold", lead: 13 },
      { size: 9.4, face: "bold", color: green },
    ),
    ...rows(item.meta, { size: 8.8, color: muted, lead: 12 }),
    ...rows(item.text, { size: 11, face: "serif", lead: 14, before: 2 }),
    ...rows(item.quote, {
      size: 9.6,
      face: "serif",
      color: muted,
      lead: 12.5,
      before: 2,
    }),
    ...(item.facts ?? []).flatMap((fact, at) =>
      rows(fact, { size: 8.6, color: ink, lead: 11.5, before: at ? 0 : 2 }),
    ),
  ];
  const group = (item: PressGroup): Line[] =>
    rows(item.title, { size: 9, face: "bold", color: green, lead: 12 });
  return { rows, story, group };
}

/** The section as blocks: a group's title stays with its first story, a short story stays whole. */
function blocksOf(p: Pen, section: PressSection, max: number): Block[] {
  const set = setter(p, max);
  return section.groups.flatMap((group) => {
    const title = set.group(group);
    return group.stories.flatMap((item, at): Block[] => {
      const story = set.story(item);
      const whole: Block =
        at === 0
          ? { air: 13, lines: [...title, ...story], again: [], ruled: false }
          : { air: 8, lines: story, again: title, ruled: true };
      if (tall(whole.lines) <= WHOLE) return [whole];
      const opening = whole.lines.length - story.length + 3;
      return [
        { ...whole, lines: whole.lines.slice(0, opening) },
        ...whole.lines.slice(opening).map(
          (line): Block => ({
            air: 0,
            lines: [line],
            again: title,
            ruled: false,
          }),
        ),
      ];
    });
  });
}

/** How many blocks from `from` on stand in a column of this height. */
function filled(blocks: readonly Block[], from: number, height: number) {
  let used = 0;
  let at = from;
  for (; at < blocks.length; at++) {
    const block = blocks[at];
    if (!block) break;
    used += tall(block.lines);
    used += at === from ? tall(block.again) : block.air;
    if (used > height) break;
  }
  return at;
}

/** Splits the blocks over two columns: level when all fit, else both full. */
function spread(blocks: readonly Block[], from: number, room: number) {
  for (let height = 24; height < room; height += 6) {
    const turn = filled(blocks, from, height);
    if (filled(blocks, turn, height) === blocks.length)
      return { turn, end: blocks.length };
  }
  const turn = filled(blocks, from, room);
  return { turn, end: filled(blocks, turn, room) };
}

function drawColumn(
  p: Pen,
  blocks: readonly Block[],
  x: number,
  top: number,
  width: number,
): number {
  let y = top;
  blocks.forEach((block, at) => {
    if (at > 0) {
      if (block.ruled) p.line(y + block.air / 2 + 1, x, width);
      y += block.air;
    }
    for (const line of at > 0
      ? block.lines
      : [...block.again, ...block.lines]) {
      y += line.drop;
      line.draw(x, y);
    }
  });
  return y;
}

/** Draws the blocks from `from` on that fit under `y`: where they end, and the next one. */
function drawColumns(
  p: Pen,
  blocks: readonly Block[],
  from: number,
  y: number,
  width: number,
) {
  const room = BOTTOM - y;
  if (width === WIDTH) {
    const next = filled(blocks, from, room);
    return {
      next,
      low: drawColumn(p, blocks.slice(from, next), LEFT, y, width),
    };
  }
  const { turn, end } = spread(blocks, from, room);
  const right = LEFT + COLUMN + GUTTER;
  const low = Math.max(
    drawColumn(p, blocks.slice(from, turn), LEFT, y, width),
    drawColumn(p, blocks.slice(turn, end), right, y, width),
  );
  if (end > turn) p.box(right - GUTTER / 2, y + 4, 0.55, low - y, p.inks.rule);
  return { next: end, low };
}

/** The head a section carries on under, on every page after its first. */
function continuedHead(p: Pen, title: string): number {
  p.text(title, LEFT, TOP + 12, {
    size: 13,
    face: "serif",
    color: p.inks.muted,
  });
  p.line(TOP + 19);
  return TOP + 22;
}

/**
 * Sets the sections one after another in two columns, each opening where the
 * one before it ends. A section longer than its page goes on under its title
 * on the next. Returns the page each section opens on.
 */
export function flowSections(
  p: Pen,
  { sections, continued }: Pick<PressEdition, "sections" | "continued">,
  newPage: () => void,
): ReadonlyMap<SectionKey, number> {
  const opens = new Map<SectionKey, number>();
  let y: number = BOTTOM;
  for (const section of sections) {
    const stories = section.groups.reduce((n, g) => n + g.stories.length, 0);
    // One story in a half-width column would leave the other half blank.
    const width = stories > 1 ? COLUMN : WIDTH;
    const blocks = blocksOf(p, section, width);
    const first = tall(blocks[0]?.lines ?? []);
    const level = blocks.reduce((sum, b) => sum + tall(b.lines), 0) / 2;
    y += 24;
    if (y + HEAD + Math.max(first, Math.min(level, OPENING)) > BOTTOM) {
      newPage();
      y = TOP;
    }
    opens.set(section.key, p.sheets.length);
    p.line(y, LEFT, WIDTH, 1.1, p.inks.ink);
    p.text(section.title, LEFT, y + 25, { size: 22, face: "serif" });
    p.line(y + 34, LEFT, WIDTH);
    y += HEAD;
    for (let from = 0; from < blocks.length; ) {
      if (from > 0) {
        newPage();
        y = continuedHead(p, continued(section.title));
      }
      const { next, low } = drawColumns(p, blocks, from, y, width);
      from = next;
      y = low;
    }
    y = drawFoot(p, section, y, newPage);
  }
  return opens;
}

/** The section's totals and what was not read, under its columns. */
function drawFoot(
  p: Pen,
  section: PressSection,
  from: number,
  newPage: () => void,
): number {
  const set = setter(p, WIDTH);
  let y = from + (section.groups.length ? 7 : 0);
  for (const words of section.foot)
    for (const row of set.rows(words, {
      size: 9,
      color: p.inks.muted,
      lead: 13,
    })) {
      if (y + row.drop > BOTTOM) {
        newPage();
        y = TOP;
      }
      y += row.drop;
      row.draw(LEFT, y);
    }
  return y;
}
