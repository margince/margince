// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** An A4 page in PDF points; the canvas draws it at twice that. */
export const PAGE = { width: 595, height: 842 } as const;
const SCALE = 2;

/** The measure every page is set in, and the last line above its foot. */
export const LEFT = 33;
export const WIDTH = 529;
export const BOTTOM = 785;

export type PressInks = Readonly<{
  ink: string;
  muted: string;
  green: string;
  rule: string;
  paper: string;
  tint: string;
  band: string;
}>;

export type PressFaces = Readonly<{ serif: string; sans: string }>;

type Face = "sans" | "bold" | "serif";

export type TextStyle = Readonly<{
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
    faces: { serif: read("--fontFamilySerif"), sans: read("--fontFamilyBody") },
  };
}

/** A cut line's ending, with no separator left hanging before the ellipsis. */
const cutOff = (row: string) => `${row.replace(/[\s·,;:]+$/u, "")}…`;

/** A word cut into pieces that each fit, for one wider than its measure. */
function pieces(word: string, fits: (part: string) => boolean): string[] {
  const cut: string[] = [];
  for (const letter of word) {
    const last = cut.at(-1);
    if (last !== undefined && fits(last + letter))
      cut[cut.length - 1] = last + letter;
    else cut.push(letter);
  }
  return cut;
}

/**
 * One pen over a growing stack of pages. A single line of `text` that does not
 * fit its measure first narrows, then ends in an ellipsis, so a long name never
 * runs over a rule. `wrap` never cuts: it returns as many lines as it takes.
 */
export function pen(inks: PressInks, faces: PressFaces) {
  const sheets: HTMLCanvasElement[] = [];
  let g: CanvasRenderingContext2D | null = null;
  const font = (face: Face, size: number) =>
    `${face === "bold" ? 600 : 400} ${size}px ${face === "serif" ? faces.serif : faces.sans}`;
  const narrowed = (words: string, style: TextStyle, max: number) => {
    if (!g) return { words, size: style.size };
    let size = style.size;
    g.font = font(style.face ?? "sans", size);
    const wide = g.measureText(words).width;
    if (wide <= max) return { words, size };
    size = Math.max(size * 0.86, (size * max) / wide);
    g.font = font(style.face ?? "sans", size);
    let cut = words;
    while (cut && g.measureText(`${cut}…`).width > max) cut = cut.slice(0, -1);
    return {
      words: g.measureText(words).width <= max ? words : cutOff(cut),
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
    g.font = font(style.face ?? "sans", set.size);
    g.fillStyle = style.color ?? inks.ink;
    g.textAlign = style.align ?? "left";
    g.fillText(set.words, x, y);
  };
  /** How wide the words run on one line, never more than their measure. */
  const width = (words: string, style: TextStyle) => {
    if (!g) return 0;
    g.font = font(style.face ?? "sans", style.size);
    return Math.min(g.measureText(words).width, style.max ?? WIDTH);
  };
  const wrap = (raw: string, style: TextStyle): string[] => {
    if (!g) return [];
    const max = style.max ?? WIDTH;
    g.font = font(style.face ?? "sans", style.size);
    const fits = (words: string) => !g || g.measureText(words).width <= max;
    const set: string[] = [];
    for (const word of raw.trim().split(/\s+/).filter(Boolean)) {
      const last = set.at(-1);
      if (last !== undefined && fits(`${last} ${word}`))
        set[set.length - 1] = `${last} ${word}`;
      else set.push(...(fits(word) ? [word] : pieces(word, fits)));
    }
    return set;
  };
  /** Sets words over at most `rows` lines and returns where the next line starts. */
  const paragraph = (
    raw: string,
    x: number,
    y: number,
    style: TextStyle & { lead: number; rows: number },
  ) => {
    const all = wrap(raw, style);
    const set = all.slice(0, style.rows);
    set.forEach((row, at) => {
      const cut = at === style.rows - 1 && all.length > style.rows;
      text(cut ? cutOff(row) : row, x, y + at * style.lead, style);
    });
    return y + set.length * style.lead;
  };
  /** Draws a picture in its own units, scaled, with its corner at x, y. */
  const picture = (
    x: number,
    y: number,
    scale: number,
    draw: (context: CanvasRenderingContext2D) => void,
  ) => {
    if (!g) return;
    g.save();
    g.translate(x, y);
    g.scale(scale, scale);
    draw(g);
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
  return {
    sheets,
    inks,
    box,
    line,
    text,
    width,
    wrap,
    paragraph,
    picture,
    page,
    select,
  };
}

export type Pen = ReturnType<typeof pen>;
