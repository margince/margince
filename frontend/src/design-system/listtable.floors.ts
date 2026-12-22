// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Floors for the column layout: the widest figure each numeric column holds on
// screen, and the whole label of each header.

import { type RefObject, useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { onFontsLoaded } from "./fontsloaded";
import type { ColumnFloors, SizedColumn } from "./listtable.layout";
import { sizeOf } from "./listtable.sizes";

/**
 * The class of `CellStrip`. A strip ends in an ellipsis by design, so a cell
 * that holds one is not a figure and sets no floor.
 */
export const CELL_STRIP_CLASS = "lt-strip";

/**
 * The class of `CellGloss`. A gloss wraps under the figure it explains, so its
 * words set no floor and only the figure decides the column's width.
 */
export const CELL_GLOSS_CLASS = "lt-gloss";

/**
 * The class of `CellAside`'s aside. It is no figure, so it raises the floor
 * only by `ASIDE_FLOOR_CAP` at most, and it is cut where it runs longer.
 */
export const CELL_ASIDE_CLASS = "lt-aside";

/**
 * The most an aside adds to its column's floor, its 8px gap included. The
 * withheld eye, three 20px faces a gap apart and a "+99" take 123 to 125px.
 * AvatarStack draws no wider count, as past 99 it reads "99+". Browser builds
 * draw the text a little wider or narrower. So 7px over the widest keeps that
 * aside whole. A longer aside widens the column no more.
 */
export const ASIDE_FLOOR_CAP = 132;

/** The class of the marks for an empty, withheld or pending value: none is a figure. */
export const CELL_MARK_CLASS = "lt-mark";

/** The class of a placeholder row while a page loads. Its bones measure nothing. */
export const PLACEHOLDER_ROW_CLASS = "lt-loading";

const NOT_INK = [CELL_GLOSS_CLASS, CELL_ASIDE_CLASS, CELL_MARK_CLASS, "sr-only"]
  .map((name) => `.${name}`)
  .join(", ");

// A glyph or a badge draws past its text. A badge in a strip gives way only
// once the words beside it have, so its box is its own width.
const DRAWN = "svg, img, .badge";

const inkOnly =
  (unread: string): NodeFilter =>
  (text) =>
    text.parentElement?.closest(unread)
      ? NodeFilter.FILTER_REJECT
      : NodeFilter.FILTER_ACCEPT;

/**
 * The ink width of a cell's text plus its padding. Text, not boxes: a box that
 * gives way to its cell reports the cell's width back. The floor would then
 * hold the column where it already stands.
 */
function inkWidth(
  cell: HTMLTableCellElement,
  drawn: readonly Element[] = [],
): number {
  const span = inkSpan(cell, inkOnly(NOT_INK), drawn);
  return span === 0 ? 0 : Math.ceil(span + paddingOf(cell)) + 1;
}

/** From the leftmost to the rightmost ink of the text `read` takes and of `drawn`. */
function inkSpan(
  root: Element,
  read: NodeFilter,
  drawn: readonly Element[],
): number {
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, read);
  const range = document.createRange();
  const boxes: DOMRect[] = drawn.map((element) =>
    element.getBoundingClientRect(),
  );
  for (let text = walker.nextNode(); text; text = walker.nextNode()) {
    range.selectNodeContents(text);
    boxes.push(range.getBoundingClientRect());
  }
  let left = Number.POSITIVE_INFINITY;
  let right = Number.NEGATIVE_INFINITY;
  for (const box of boxes.filter((one) => one.width > 0)) {
    left = Math.min(left, box.left);
    right = Math.max(right, box.right);
  }
  return right <= left ? 0 : right - left;
}

/** What an aside adds to its figure's width: its ink and gap, up to the cap. */
function asideWidth(cell: HTMLTableCellElement): number {
  const aside = cell.querySelector(`.${CELL_ASIDE_CLASS}`);
  if (!aside) {
    return 0;
  }
  // A screen reader's words are laid out on one line, though never seen.
  const drawn = Array.from(aside.querySelectorAll(`${DRAWN}, .avatar`)).filter(
    (element) => element.closest(".sr-only") === null,
  );
  const ink = inkSpan(aside, inkOnly(".sr-only"), drawn);
  if (ink === 0) {
    return 0;
  }
  const line = aside.parentElement;
  const gap = line
    ? Number.parseFloat(getComputedStyle(line).columnGap) || 0
    : 0;
  return Math.min(Math.ceil(ink + gap), ASIDE_FLOOR_CAP);
}

function paddingOf(cell: HTMLTableCellElement): number {
  const style = getComputedStyle(cell);
  // A side with no padding declared reads as an empty string, which is zero.
  return (
    (Number.parseFloat(style.paddingLeft) || 0) +
    (Number.parseFloat(style.paddingRight) || 0)
  );
}

/**
 * A header's whole label on its one line, with the sort arrow's slot and the
 * cell's padding. A narrower column would cut the label.
 */
function headerWidth(cell: HTMLTableCellElement): number {
  const label = cell.querySelector(".lt-head-label");
  if (!label) {
    return 0;
  }
  const range = document.createRange();
  range.selectNodeContents(label);
  const inked = Array.from(range.getClientRects()).reduce(
    (sum, piece) => sum + piece.width,
    0,
  );
  if (inked === 0) {
    return 0;
  }
  const arrow = cell.querySelector(".lt-arrow")?.getBoundingClientRect().width;
  const button = cell.querySelector(".lt-sort");
  const slot =
    arrow && button
      ? arrow + (Number.parseFloat(getComputedStyle(button).columnGap) || 0)
      : 0;
  return Math.ceil(inked + slot + paddingOf(cell)) + 1;
}

/** Where each column that passes `measured` sits, as `index:key` pairs. */
function placesOf(
  shown: readonly SizedColumn[],
  measured: (column: SizedColumn) => boolean,
): string {
  return shown
    .flatMap((column, index) =>
      measured(column) ? [`${index}:${column.key}`] : [],
    )
    .join(" ");
}

function eachPlace(places: string): [number, string][] {
  if (places === "") {
    return [];
  }
  return places.split(" ").map((place) => {
    const colon = place.indexOf(":");
    return [Number(place.slice(0, colon)), place.slice(colon + 1)];
  });
}

// The identity column's minimum already holds its header, and a verb column's
// header is never drawn.
const headed = (column: SizedColumn) => !column.fixed && !column.verbs;

/** Which columns are measured: numeric ones for figures, the rest for headers, fitted ones for their widest value. */
type Places = Readonly<{ numeric: string; headed: string; fitted: string }>;

/**
 * The widest figure each numeric column holds on screen now, with its aside up
 * to the cap. It raises `held`, which never falls, so smaller figures paged in
 * never narrow an undragged column. A dragged width keeps the aside too, since
 * it can hold a control a reader focuses.
 */
function readFigures(
  table: HTMLTableElement,
  places: string,
  held: Record<string, number>,
): Record<string, number> {
  const onScreen: Record<string, number> = {};
  const rows = table.tBodies[0]?.rows;
  // Without layout (jsdom) a range has no box, and nothing is read.
  if (!rows || typeof Range.prototype.getBoundingClientRect !== "function") {
    return onScreen;
  }
  for (const [index, key] of eachPlace(places)) {
    for (const row of rows) {
      const cell = row.cells[index];
      if (cell && !cell.querySelector(`.${CELL_STRIP_CLASS}`)) {
        const width = inkWidth(cell) + asideWidth(cell);
        onScreen[key] = Math.max(onScreen[key] ?? 0, width);
      }
    }
    held[key] = Math.max(held[key] ?? 0, onScreen[key] ?? 0);
  }
  return onScreen;
}

/**
 * The widest value each fitted column draws on screen now: its text with the
 * glyphs and badges around it. A cut cell's text keeps its whole width, so a
 * narrowed column reads back what it holds and the width settles.
 */
function readFits(
  table: HTMLTableElement,
  places: string,
): Record<string, number> {
  const held: Record<string, number> = {};
  const rows = table.tBodies[0]?.rows;
  if (!rows || typeof Range.prototype.getBoundingClientRect !== "function") {
    return held;
  }
  for (const [index, key] of eachPlace(places)) {
    for (const row of rows) {
      const cell = row.cells[index];
      if (!cell) {
        continue;
      }
      const drawn = Array.from(cell.querySelectorAll(DRAWN)).filter(
        (element) => element.closest(NOT_INK) === null,
      );
      held[key] = Math.max(held[key] ?? 0, inkWidth(cell, drawn));
    }
  }
  return held;
}

/**
 * Raises `held` to each header's label as drawn now. Only `held`: a reader may
 * drag a column narrower than its header.
 */
function readHeaders(
  table: HTMLTableElement,
  places: string,
  held: Record<string, number>,
) {
  if (typeof Range.prototype.getClientRects !== "function") {
    return;
  }
  // happy-dom draws a table section with no `rows`.
  const cells = table.tHead?.rows?.[0]?.cells;
  if (!cells) {
    return;
  }
  for (const [index, key] of eachPlace(places)) {
    const cell = cells[index];
    if (cell) {
      held[key] = Math.max(held[key] ?? 0, headerWidth(cell));
    }
  }
}

/** What the body holds: placeholder rows, records, or neither (an empty or failed list). */
function bodyOf(table: HTMLTableElement): "placeholders" | "records" | "none" {
  const rows = table.tBodies[0]?.rows;
  if (!rows || rows.length === 0) {
    return "none";
  }
  if (rows[0]?.classList.contains(PLACEHOLDER_ROW_CLASS)) {
    return "placeholders";
  }
  return rows[0]?.classList.contains("lt-empty") ? "none" : "records";
}

/**
 * The floors the last rows of records gave, which placeholder rows keep, so
 * the records that replace them land in the widths they will hold.
 */
type Settled = Readonly<{
  last: () => string | null;
  keep: (floors: string) => void;
}>;

/**
 * Measures the table now and again when its text changes or it resizes: a new
 * page, search or locale, or a font arriving. Returns what stops the watch.
 */
function watchFloors(
  table: HTMLTableElement,
  places: Places,
  publish: (floors: string) => void,
  settled: Settled,
): () => void {
  let figures: Record<string, number> = {};
  const read = () => {
    const body = bodyOf(table);
    const last = settled.last();
    if (body === "placeholders" && last !== null) {
      return last;
    }
    // A bone has no ink, so reading one would pull a fitted column to its least.
    const measured = body !== "placeholders";
    const onScreen = measured
      ? readFigures(table, places.numeric, figures)
      : {};
    // Headers and fits start over on each read, so a shorter language or page
    // gives back the room; only figures keep what earlier pages held.
    const held = { ...figures };
    readHeaders(table, places.headed, held);
    const fit = measured ? readFits(table, places.fitted) : {};
    const floors = JSON.stringify({
      held,
      onScreen,
      fit,
    } satisfies ColumnFloors);
    if (body === "records") {
      settled.keep(floors);
    }
    return floors;
  };
  publish(read());
  // Renders before the frame paints, so new rows show no figure cut short. A
  // resize stays scheduled, since rendering inside it resizes the table again.
  const publishNow = () => {
    const floors = read();
    flushSync(() => publish(floors));
  };
  const mutations = new MutationObserver(publishNow);
  mutations.observe(table, {
    childList: true,
    subtree: true,
    characterData: true,
  });
  const resizes =
    typeof ResizeObserver === "undefined"
      ? null
      : new ResizeObserver(() => publish(read()));
  resizes?.observe(table);
  // A face that swaps in need not resize the table, so its words are read again.
  // Figures held in the face it replaced no longer give a width, so they go.
  const stopFonts = onFontsLoaded(() => {
    figures = {};
    publishNow();
  });
  return () => {
    mutations.disconnect();
    resizes?.disconnect();
    stopFonts();
  };
}

type Watch = Readonly<{
  table: HTMLTableElement;
  places: string;
  stop: () => void;
}>;

// Per `widthsKey`, for the page's life. A list opened again loads into the
// widths its records gave last time, not those of an empty table.
const settledByTable = new Map<string, string>();

function rememberedFor(widthsKey: string | undefined): string | null {
  return widthsKey === undefined
    ? null
    : (settledByTable.get(widthsKey) ?? null);
}

/**
 * The floors as JSON, so an unchanged reading renders nothing. A render that
 * changed neither the table nor its columns measures nothing.
 */
export function useColumnFloors(
  shown: readonly SizedColumn[],
  head: RefObject<HTMLTableElement | null>,
  widthsKey?: string,
): string {
  const places: Places = {
    numeric: placesOf(shown, (column) => column.numeric === true),
    headed: placesOf(shown, headed),
    fitted: placesOf(shown, (column) => sizeOf(column).fitsContent === true),
  };
  const key = `${places.numeric}|${places.headed}|${places.fitted}`;
  const [floors, setFloors] = useState(
    () => rememberedFor(widthsKey) ?? NO_FLOORS,
  );
  // This mount's own reading, for a table with no `widthsKey` to share it under.
  const kept = useRef<string | null>(null);
  const settled: Settled = {
    last: () => kept.current ?? rememberedFor(widthsKey),
    keep: (next) => {
      kept.current = next;
      if (widthsKey !== undefined) {
        settledByTable.set(widthsKey, next);
      }
    },
  };
  const watched = useRef<Watch | null>(null);
  // Every render, since the table comes and goes with the empty state. The
  // check is two comparisons; the watch above does the walking.
  useLayoutEffect(() => {
    const table = head.current;
    const current = watched.current;
    if (current?.table === table && current.places === key) {
      return;
    }
    current?.stop();
    watched.current =
      table && key !== "||"
        ? {
            table,
            places: key,
            stop: watchFloors(table, places, setFloors, settled),
          }
        : null;
    if (!watched.current) {
      setFloors(NO_FLOORS);
    }
  });
  // Forgotten as well as stopped. A remount, which Strict Mode runs, then
  // watches the table again instead of trusting a stopped watch.
  useLayoutEffect(
    () => () => {
      watched.current?.stop();
      watched.current = null;
    },
    [],
  );
  return floors;
}

const NO_FLOORS = JSON.stringify({
  held: {},
  onScreen: {},
  fit: {},
} satisfies ColumnFloors);
