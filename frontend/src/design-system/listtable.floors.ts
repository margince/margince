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
 * The class of `CellAside`. An aside sits after the figure on its line and is
 * cut at the column's edge, so only the figure decides the column's width.
 */
export const CELL_ASIDE_CLASS = "lt-aside";

/** The class of the marks for an empty, withheld or pending value: none is a figure. */
export const CELL_MARK_CLASS = "lt-mark";

const NOT_INK = [CELL_GLOSS_CLASS, CELL_ASIDE_CLASS, CELL_MARK_CLASS, "sr-only"]
  .map((name) => `.${name}`)
  .join(", ");

const inkOnly: NodeFilter = (text) =>
  text.parentElement?.closest(NOT_INK)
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
  const walker = document.createTreeWalker(cell, NodeFilter.SHOW_TEXT, inkOnly);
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
  if (right <= left) {
    return 0;
  }
  return Math.ceil(right - left + paddingOf(cell)) + 1;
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
 * The widest figure each numeric column holds on screen now. It raises `held`,
 * which never falls, so smaller figures paged in never narrow an undragged
 * column.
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
        onScreen[key] = Math.max(onScreen[key] ?? 0, inkWidth(cell));
      }
    }
    held[key] = Math.max(held[key] ?? 0, onScreen[key] ?? 0);
  }
  return onScreen;
}

// A glyph or a badge draws past its text. A badge in a strip gives way only
// once the words beside it have, so its box is its own width.
const DRAWN = "svg, img, .badge";

/**
 * Raises `held` to the widest value each fitted column draws on screen now:
 * its text with the glyphs and badges around it.
 */
function readFits(
  table: HTMLTableElement,
  places: string,
  held: Record<string, number>,
) {
  const rows = table.tBodies[0]?.rows;
  if (!rows || typeof Range.prototype.getBoundingClientRect !== "function") {
    return;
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

/**
 * Measures the table now and again when its text changes or it resizes: a new
 * page, search or locale, or a font arriving. Returns what stops the watch.
 */
function watchFloors(
  table: HTMLTableElement,
  places: Places,
  publish: (floors: string) => void,
): () => void {
  const figures: Record<string, number> = {};
  const fit: Record<string, number> = {};
  const read = () => {
    const onScreen = readFigures(table, places.numeric, figures);
    // Headers start over on each read, so a shorter language lets go of the
    // longer one's words; only figures keep what earlier pages held.
    const held = { ...figures };
    readHeaders(table, places.headed, held);
    readFits(table, places.fitted, fit);
    return JSON.stringify({ held, onScreen, fit } satisfies ColumnFloors);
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
  const stopFonts = onFontsLoaded(publishNow);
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

/**
 * The floors as JSON, so an unchanged reading renders nothing. A render that
 * changed neither the table nor its columns measures nothing.
 */
export function useColumnFloors(
  shown: readonly SizedColumn[],
  head: RefObject<HTMLTableElement | null>,
): string {
  const places: Places = {
    numeric: placesOf(shown, (column) => column.numeric === true),
    headed: placesOf(shown, headed),
    fitted: placesOf(shown, (column) => sizeOf(column).fitsContent === true),
  };
  const key = `${places.numeric}|${places.headed}|${places.fitted}`;
  const [floors, setFloors] = useState(NO_FLOORS);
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
        ? { table, places: key, stop: watchFloors(table, places, setFloors) }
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
