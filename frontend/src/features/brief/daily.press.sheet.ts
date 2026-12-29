// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type {
  PressColumn,
  PressEdition,
  PressTable,
} from "./daily.press.edition";
import { COLUMN_ROWS } from "./daily.press.edition";
import { LETTERS, LETTERS_BOX } from "./daily.wordmark.outline";

/** An A4 page in PDF points; the canvas draws it at twice that. */
export const PAGE = { width: 595, height: 842 } as const;
const SCALE = 2;
const LEFT = 33;
const WIDTH = 529;
const BOTTOM = 785;

export type PressInks = Readonly<{
  ink: string;
  muted: string;
  green: string;
  rule: string;
  paper: string;
  tint: string;
  band: string;
}>;

export type PressFaces = Readonly<{
  serif: string;
  sans: string;
  serifSpacing: string;
}>;

type Face = "sans" | "bold" | "serif";

type TextStyle = Readonly<{
  size: number;
  face?: Face;
  color?: string;
  max?: number;
  align?: CanvasTextAlign;
}>;

/** Reads the print inks and faces from the design tokens. */
export function pressLook(root: Element): {
  inks: PressInks;
  faces: PressFaces;
} {
  const style = getComputedStyle(root);
  const read = (name: string) => style.getPropertyValue(name).trim();
  return {
    inks: {
      ink: read("--printInk"),
      muted: read("--printMuted"),
      green: read("--printGreen"),
      rule: read("--printRule"),
      paper: read("--printPaper"),
      tint: read("--printTint"),
      band: read("--printBand"),
    },
    faces: {
      serif: read("--fontFamilySerif"),
      sans: read("--fontFamilyBody"),
      serifSpacing: read("--letterSpacingSerif"),
    },
  };
}

/**
 * One pen over a growing stack of pages. Text that does not fit its measure
 * first narrows, then ends in an ellipsis, so a long name never runs over a rule.
 */
function pen(inks: PressInks, faces: PressFaces) {
  const sheets: HTMLCanvasElement[] = [];
  let g: CanvasRenderingContext2D | null = null;
  const setType = (
    on: CanvasRenderingContext2D,
    { face = "sans", size }: Pick<TextStyle, "face" | "size">,
  ) => {
    on.font = `${face === "bold" ? 600 : 400} ${size}px ${face === "serif" ? faces.serif : faces.sans}`;
    on.letterSpacing = face === "serif" ? faces.serifSpacing : "0px";
  };
  const narrowed = (words: string, style: TextStyle, max: number) => {
    if (!g) return { words, size: style.size };
    let size = style.size;
    setType(g, style);
    const wide = g.measureText(words).width;
    if (wide <= max) return { words, size };
    size = Math.max(size * 0.86, (size * max) / wide);
    setType(g, { face: style.face, size });
    let cut = words;
    while (cut && g.measureText(`${cut}…`).width > max) cut = cut.slice(0, -1);
    return {
      words: g.measureText(words).width <= max ? words : `${cut.trimEnd()}…`,
      size,
    };
  };
  const box = (x: number, y: number, w: number, h: number, color: string) => {
    if (!g) return;
    g.fillStyle = color;
    g.fillRect(x, y, w, h);
  };
  const line = (y: number, x = LEFT, w = WIDTH, h = 0.55, color = inks.rule) =>
    box(x, y, w, h, color);
  const text = (raw: string, x: number, y: number, style: TextStyle) => {
    const words = raw.replace(/\s+/g, " ").trim();
    if (!g || !words) return;
    const set = narrowed(words, style, style.max ?? WIDTH);
    setType(g, { face: style.face, size: set.size });
    g.fillStyle = style.color ?? inks.ink;
    g.textAlign = style.align ?? "left";
    g.fillText(set.words, x, y);
  };
  /** Wraps words over at most `rows` lines and returns where the next line starts. */
  const paragraph = (
    raw: string,
    x: number,
    y: number,
    style: TextStyle & { lead: number; rows: number },
  ) => {
    const words = raw.trim().split(/\s+/).filter(Boolean);
    const max = style.max ?? WIDTH;
    let at = y;
    for (let row = 0; row < style.rows && words.length > 0 && g; row++) {
      setType(g, style);
      let set = words.shift() ?? "";
      while (words.length && g.measureText(`${set} ${words[0]}`).width <= max)
        set += ` ${words.shift()}`;
      if (row === style.rows - 1 && words.length) set += "…";
      text(set, x, at, style);
      at += style.lead;
    }
    return at;
  };
  /** Draws the name from the outlines the screen uses, centred on the page. */
  const nameplate = (baseline: number, width: number) => {
    if (!g) return;
    const scale = width / LETTERS_BOX.width;
    g.save();
    g.translate((PAGE.width - width) / 2 - LETTERS_BOX.x * scale, baseline);
    g.scale(scale, scale);
    g.fillStyle = inks.ink;
    g.fill(new Path2D(LETTERS));
    g.restore();
  };
  const page = () => {
    const sheet = document.createElement("canvas");
    sheet.width = PAGE.width * SCALE;
    sheet.height = PAGE.height * SCALE;
    g = sheet.getContext("2d");
    g?.scale(SCALE, SCALE);
    sheets.push(sheet);
    box(0, 0, PAGE.width, PAGE.height, inks.paper);
  };
  const select = (sheet: HTMLCanvasElement) => {
    g = sheet.getContext("2d");
  };
  return { sheets, box, line, text, paragraph, nameplate, page, select };
}

type Pen = ReturnType<typeof pen>;

/** The nameplate: large on the front page, a running head after it. */
function masthead(p: Pen, ed: PressEdition, inks: PressInks, front: boolean) {
  p.page();
  p.line(29, LEFT, WIDTH, 1.8, inks.ink);
  p.line(33, LEFT, WIDTH, 0.6, inks.ink);
  if (front) p.nameplate(92, 376);
  else p.nameplate(63, 168);
  const y = front ? 111 : 75;
  p.line(y, LEFT, WIDTH, 0.55, inks.ink);
  p.text(ed.date, LEFT, y + 14, { size: 9, color: inks.muted, max: 300 });
  p.text(ed.edition, LEFT + WIDTH, y + 14, {
    size: 9,
    face: "bold",
    color: inks.green,
    max: 204,
    align: "right",
  });
  p.line(y + 21, LEFT, WIDTH, 1, inks.ink);
  p.line(y + 24, LEFT, WIDTH, 0.5, inks.ink);
}

const COLUMN_WIDTH = 246;

function column(
  p: Pen,
  inks: PressInks,
  col: PressColumn,
  x: number,
  y: number,
) {
  p.line(y, x, COLUMN_WIDTH, 1.1, inks.ink);
  p.text(col.title, x, y + 22, { size: 18, face: "serif", max: COLUMN_WIDTH });
  p.line(y + 30, x, COLUMN_WIDTH);
  let at = y + 48;
  if (col.rows.length === 0)
    p.text(col.empty, x, at, {
      size: 10,
      color: inks.muted,
      max: COLUMN_WIDTH,
    });
  const rows = col.rows.slice(0, COLUMN_ROWS);
  rows.forEach(([title, detail], index) => {
    p.text(title, x, at, { size: 10.7, face: "bold", max: COLUMN_WIDTH });
    p.text(detail, x, at + 14, {
      size: 9.1,
      color: inks.muted,
      max: COLUMN_WIDTH,
    });
    if (index < rows.length - 1) p.line(at + 23, x, COLUMN_WIDTH);
    at += 41;
  });
}

/** The front page: the lead story and its kicker, the meeting box, four columns. */
function frontPage(p: Pen, ed: PressEdition, inks: PressInks) {
  masthead(p, ed, inks, true);
  p.text(ed.kicker, LEFT, 158, {
    size: 10,
    face: "bold",
    color: inks.green,
    max: 338,
  });
  const after = p.paragraph(ed.headline, LEFT, 198, {
    size: 30,
    lead: 32,
    rows: 3,
    face: "serif",
    max: 328,
  });
  p.paragraph(ed.dek, LEFT, after + 6, {
    size: 12,
    lead: 16,
    rows: 3,
    face: "serif",
    max: 323,
  });
  p.box(373, 147, 189, 177, inks.tint);
  p.text(ed.feature.label, 387, 167, {
    size: 8.6,
    face: "bold",
    color: inks.green,
    max: 159,
  });
  const below = p.paragraph(ed.feature.title, 387, 203, {
    size: 19,
    lead: 21,
    rows: 3,
    face: "serif",
    max: 158,
  });
  p.text(ed.feature.detail, 387, below + 8, {
    size: 11,
    face: "bold",
    color: inks.green,
    max: 158,
  });
  p.box(297, 344, 0.55, 432, inks.rule);
  const [one, two, three, four] = ed.columns;
  if (one) column(p, inks, one, LEFT, 344);
  if (two) column(p, inks, two, 316, 344);
  if (three) column(p, inks, three, LEFT, 565);
  if (four) column(p, inks, four, 316, 565);
}

/** A list too long for its column, as a ruled table that runs onto new pages. */
function tables(p: Pen, ed: PressEdition, inks: PressInks) {
  let y = BOTTOM + 1;
  const head = (tab: PressTable, cols: readonly number[]) => {
    if (y + 82 > BOTTOM) {
      masthead(p, ed, inks, false);
      y = 119;
    }
    p.text(tab.title, LEFT, y + 16, { size: 18, face: "serif" });
    p.text(tab.count, LEFT + WIDTH, y + 15, {
      size: 8.8,
      color: inks.muted,
      max: 95,
      align: "right",
    });
    y += 24;
    p.box(LEFT, y, WIDTH, 18, inks.band);
    tab.heads.forEach((label, at) => {
      p.text(label, cols[at] ?? LEFT, y + 12, {
        size: 8.3,
        face: "bold",
        color: inks.green,
      });
    });
    y += 18;
  };
  for (const tab of ed.tables) {
    const step = WIDTH / tab.heads.length;
    const cols = tab.heads.map((_, at) => LEFT + 6 + at * step);
    head(tab, cols);
    for (const row of tab.rows) {
      if (y + 21 > BOTTOM) {
        y = BOTTOM + 1;
        head(tab, cols);
      }
      row.forEach((cell, at) => {
        p.text(cell, cols[at] ?? LEFT, y + 14, {
          size: 9.2,
          face: at === 0 ? "bold" : "sans",
          color: at === row.length - 1 ? inks.green : inks.ink,
          max: step - 9,
        });
      });
      y += 20;
      p.line(y);
    }
    y += 17;
  }
}

/** Draws the edition onto A4 canvases, one per page, each with its foot. */
export function drawEdition(
  ed: PressEdition,
  inks: PressInks,
  faces: PressFaces,
): HTMLCanvasElement[] {
  const p = pen(inks, faces);
  frontPage(p, ed, inks);
  tables(p, ed, inks);
  p.sheets.forEach((sheet, at) => {
    p.select(sheet);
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
