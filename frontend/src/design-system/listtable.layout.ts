// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// How a list table divides its width between its columns. A column the reader
// dragged keeps its width between visits. The frozen edge is measured here too.

import {
  type CSSProperties,
  type RefObject,
  type UIEvent,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { readStoredJson, STORAGE_KEYS, writeStored } from "../lib/storage";
import { MIN_COLUMN_WIDTH, SELECT_PLACE } from "./listheader";
import { splitFirstRoom } from "./listtable.firstroom";
import { useColumnFloors } from "./listtable.floors";
import { type ColumnSize, type SizedColumn, sizeOf } from "./listtable.sizes";

export type { SizedColumn } from "./listtable.sizes";

/**
 * Whether a fresh reading of the scroller's width should be adopted.
 *
 * With classic scrollbars the reading can flip between two widths, as each
 * scrollbar brings in the other. React then fails with "Maximum update depth
 * exceeded". So a return to the width of a render ago is refused, and a real
 * resize still lands with a third width.
 */
export function widthWorthAdopting(
  next: number,
  current: number,
  beforeThat: number,
): boolean {
  return next !== current && next !== beforeThat;
}

/**
 * A column's size, raised to its floor: the widest figure a numeric column
 * holds, or its header's label. No figure or label is cut to fit a share.
 */
function boundsOf(column: SizedColumn, floors: ColumnFloors): ColumnSize {
  const size = fittedSize(sizeOf(column), floors.fit?.[column.key]);
  const floor = floors.held[column.key] ?? 0;
  const measured =
    size.floorsMeasured === true && floors.onScreen[column.key] !== undefined;
  return {
    ...size,
    min: measured
      ? Math.max(floor, MIN_COLUMN_WIDTH)
      : Math.max(size.min, floor),
    max: size.max === undefined ? undefined : Math.max(size.max, floor),
  };
}

/** The narrowest a dragged column is drawn: the identity column also holds the box. */
function leastWidth(column: SizedColumn, ticks: boolean): number {
  return MIN_COLUMN_WIDTH + (column.fixed && ticks ? SELECT_PLACE : 0);
}

/** The width a column's widest value takes before the first room is split. */
function aheadOf(
  column: SizedColumn,
  floors: ColumnFloors,
): number | undefined {
  const { fitsFirst } = sizeOf(column);
  const widest = floors.fit?.[column.key];
  return fitsFirst === undefined || widest === undefined
    ? undefined
    : Math.min(widest, fitsFirst);
}

function fittedSize(size: ColumnSize, widest: number | undefined): ColumnSize {
  if (!size.fitsContent || widest === undefined) {
    return size;
  }
  const fit = Math.max(size.min, widest);
  const least = (bound: number | undefined) =>
    bound === undefined ? fit : Math.min(bound, fit);
  return { ...size, max: least(size.max), first: least(size.first) };
}

/**
 * The table's width floor, as the custom property the stylesheet reads.
 *
 * Declared rather than asserted onto `CSSProperties`: a cast would claim React
 * knows this property. The intersection says what is true.
 */
type FloorStyle = CSSProperties & Readonly<{ "--lt-floor": string }>;

export function floorStyle(floor: number): FloorStyle {
  return { "--lt-floor": `${floor}px` };
}

// Stored per table, so a column widened for one list's data stays that way
// tomorrow and never reshapes another list.
function readWidths(key?: string): Record<string, number> {
  if (!key) {
    return {};
  }
  return (
    readStoredJson(
      { family: STORAGE_KEYS.tableWidths, member: key },
      widthsIn,
    ) ?? {}
  );
}

function widthsIn(value: unknown): Record<string, number> | null {
  if (typeof value !== "object" || value === null) {
    return null;
  }
  return Object.fromEntries(
    Object.entries(value).filter(
      (entry): entry is [string, number] =>
        typeof entry[1] === "number" && Number.isFinite(entry[1]),
    ),
  );
}

function floorsIn(value: unknown): ColumnFloors {
  if (typeof value !== "object" || value === null) {
    return NO_FLOORS;
  }
  return {
    held: widthsIn(Reflect.get(value, "held")) ?? {},
    onScreen: widthsIn(Reflect.get(value, "onScreen")) ?? {},
    fit: widthsIn(Reflect.get(value, "fit")) ?? {},
  };
}

function writeWidths(key: string | undefined, widths: Record<string, number>) {
  if (!key) {
    return;
  }
  writeStored(
    { family: STORAGE_KEYS.tableWidths, member: key },
    JSON.stringify(widths),
  );
}

type Widths = Readonly<Record<string, number>>;

/**
 * Each column's floor held since the table mounted, from its figures and its
 * header, and each numeric column's widest figure on screen now. A dragged
 * width answers only to the figures on screen.
 */
export type ColumnFloors = Readonly<{
  held: Widths;
  onScreen: Widths;
  /** The widest value each column that fits its content has drawn. */
  fit?: Widths;
}>;

const NO_FLOORS: ColumnFloors = { held: {}, onScreen: {} };

/** Every shown column's width, and where the row stops shrinking. */
export type ColumnLayout = Readonly<{
  widthOf: (column: SizedColumn) => string | undefined;
  floor: number;
  slack: string | undefined;
}>;

/**
 * Lays the shown columns out in pixels, within each one's minimum and maximum.
 * A `<col>` under fixed layout takes a bare percentage only, so no bound fits.
 *
 * Dragged columns and verb columns keep their pixels. The rest divide what is
 * left by their shares, so hiding a column widens the others. A share outside
 * its bounds holds the bound and the others divide the rest, so the row fits
 * any box with room for every minimum. `ticks` says the rows lead with a
 * selection box.
 */
export function columnLayout(
  shown: readonly SizedColumn[],
  widths: Widths,
  available: number,
  floors: ColumnFloors = NO_FLOORS,
  ticks = false,
): ColumnLayout {
  const boundsAt = (column: SizedColumn) => boundsOf(column, floors);
  const fixedWidth = (column: SizedColumn) => {
    const resized = widths[column.key];
    // A width the reader set is theirs. A figure on screen raises it, since a
    // figure cut short reads as a different number; so does its aside's control.
    if (resized) {
      // A width stored before the minimum rose is clamped on every read. A verbs
      // column states its own width, so it keeps what it measured.
      const least = column.verbs ? 0 : leastWidth(column, ticks);
      return Math.max(resized, least, floors.onScreen[column.key] ?? 0);
    }
    const { share, min } = boundsAt(column);
    return share === null ? min : undefined;
  };
  const shared = shown.filter((column) => fixedWidth(column) === undefined);
  const growsFirst = (column: SizedColumn) =>
    fixedWidth(column) === undefined && boundsAt(column).first !== undefined;
  const firstWidths = splitFirstRoom(
    shown.filter(growsFirst).map((column) => {
      const { min, first } = boundsAt(column);
      return {
        key: column.key,
        min,
        first: Math.max(first ?? min, min),
        ahead: aheadOf(column, floors),
      };
    }),
    shown
      .filter((column) => !growsFirst(column))
      .reduce(
        (room, column) => room - (fixedWidth(column) ?? boundsAt(column).min),
        available,
      ),
  );
  const limitsOf = (column: SizedColumn): ColumnSize => {
    const size = boundsAt(column);
    const first = firstWidths.get(column.key);
    return first === undefined
      ? size
      : { ...size, min: Math.max(size.min, first) };
  };
  const held = new Map<string, number>();
  const pinnedWidth = (column: SizedColumn) =>
    fixedWidth(column) ?? held.get(column.key);
  const shareOf = (column: SizedColumn) =>
    pinnedWidth(column) === undefined ? (limitsOf(column).share ?? 0) : 0;
  const sum = (of: (column: SizedColumn) => number) =>
    shown.reduce((total, column) => total + of(column), 0);
  // The shares divide what the pinned columns leave, not the whole width, or
  // the last column would be pushed off the edge.
  const spareOf = () =>
    Math.max(0, available - sum((column) => pinnedWidth(column) ?? 0));
  // Minimums settle before maximums. A floor takes width from the others and a
  // cap gives it back, so a cap set first could be undercut by a later floor.
  const outOfBounds = (): [string, number][] => {
    const free = shared.filter((column) => !held.has(column.key));
    const shareWidth = (column: SizedColumn) =>
      (spareOf() * shareOf(column)) / sum(shareOf);
    const short = free.filter(
      (column) => shareWidth(column) < limitsOf(column).min,
    );
    if (short.length > 0) {
      return short.map((column) => [column.key, limitsOf(column).min]);
    }
    return free.flatMap((column): [string, number][] => {
      const { max } = limitsOf(column);
      return max !== undefined && shareWidth(column) > max
        ? [[column.key, max]]
        : [];
    });
  };
  for (let bound = outOfBounds(); bound.length > 0; bound = outOfBounds()) {
    for (const [key, width] of bound) {
      held.set(key, width);
    }
  }
  const shares = sum(shareOf);
  const spare = spareOf();
  // Not rounded: rounding each column up makes the table wider than its box,
  // which draws a scrollbar over nothing.
  const widthPxOf = (column: SizedColumn) =>
    pinnedWidth(column) ?? (spare * shareOf(column)) / shares;
  return {
    widthOf: (column) =>
      shares <= 0 && pinnedWidth(column) === undefined
        ? undefined
        : `${widthPxOf(column)}px`,
    floor: sum(widthPxOf),
    // Once every column is pinned narrower than the page, a trailing gap takes
    // the rest. Handing it back to the columns would undo the widths just set.
    slack: shares > 0 ? "0px" : undefined,
  };
}

/**
 * How much room the columns have, which only the browser knows. It is read
 * before paint, so the first frame is right. It is re-read after every render,
 * so a body that arrives late is measured.
 */
export function useAvailableWidth(
  scroller: RefObject<HTMLDivElement | null>,
  drawsOwnTable: boolean,
): number {
  const [available, setAvailable] = useState(0);
  const [, setResized] = useState(0);
  // The width a render ago, which makes re-measuring after every render safe.
  const previous = useRef(0);
  useLayoutEffect(() => {
    if (!scroller.current) {
      return;
    }
    const next = scroller.current.clientWidth;
    if (!widthWorthAdopting(next, available, previous.current)) {
      return;
    }
    previous.current = available;
    setAvailable(next);
  });
  // Re-attached when the scroller comes or goes, since an observer holding a
  // detached node follows nothing. The dep is a trigger the effect never reads.
  // biome-ignore lint/correctness/useExhaustiveDependencies: trigger-only dep
  useEffect(() => {
    const scrolling = scroller.current;
    // Without an observer (jsdom) the widths stay right for this render and
    // simply stop following a resize.
    if (!scrolling || typeof ResizeObserver === "undefined") {
      return;
    }
    // The observer asks for a fresh look instead of measuring, so every width
    // adopted passes the oscillation guard in the layout effect above.
    const observer = new ResizeObserver(() => setResized((n) => n + 1));
    observer.observe(scrolling);
    return () => observer.disconnect();
  }, [drawsOwnTable]);
  return available;
}

/** What a header's grip calls while the reader drags a column edge. */
export type ColumnResize = Readonly<{
  resizing: boolean;
  onResizeStart: () => void;
  onResize: (key: string, width: number) => void;
  onResizeEnd: () => void;
}>;

/**
 * The column widths a reader dragged, remembered under `widthsKey`. A drag
 * measures the other columns once when it starts and writes storage once when
 * it ends. Those edges read the ref, since a handler holds stale state.
 */
function useResizedWidths(
  widthsKey: string | undefined,
  measured: () => Record<string, number>,
): ColumnResize & { widths: Widths } {
  const [widths, setWidths] = useState<Widths>(() => readWidths(widthsKey));
  const live = useRef(widths);
  const applyWidths = (next: Widths) => {
    live.current = next;
    setWidths(next);
  };
  // The table wears this while a drag runs. The grid then stops selecting text
  // and keeps the resize cursor under a pointer that left the grip.
  const [resizing, setResizing] = useState(false);
  return {
    widths,
    resizing,
    // The other columns are pinned at what they measure first, so dragging one
    // edge moves that edge and the table grows or shrinks around it.
    onResizeStart: () => {
      setResizing(true);
      applyWidths({ ...measured(), ...live.current });
    },
    onResize: (key, width) => applyWidths({ ...live.current, [key]: width }),
    onResizeEnd: () => {
      setResizing(false);
      writeWidths(widthsKey, live.current);
    },
  };
}

/**
 * The widths of the shown columns, the floor the row stops shrinking at, and
 * the handlers that let a reader drag a column edge.
 */
export function useColumnWidths(
  shown: readonly SizedColumn[],
  widthsKey: string | undefined,
  head: RefObject<HTMLTableElement | null>,
  available: number,
  ticks: boolean,
): ColumnLayout & ColumnResize {
  // What the columns are on screen now, read off the rendered header: only it
  // knows what a share actually came out as.
  const measured = (): Record<string, number> => {
    const cells = head.current?.tHead?.rows[0]?.cells;
    if (!cells) {
      return {};
    }
    return Object.fromEntries(
      shown.map((column, index) => [
        column.key,
        Math.round(cells[index]?.getBoundingClientRect().width ?? 0),
      ]),
    );
  };
  const { widths, ...resize } = useResizedWidths(widthsKey, measured);
  const floorsRead = useColumnFloors(shown, head, widthsKey);
  const floors = useMemo(() => floorsIn(JSON.parse(floorsRead)), [floorsRead]);
  return {
    ...columnLayout(shown, widths, available, floors, ticks),
    ...resize,
  };
}

/** Whether columns wait past the scroller's visible end, a pixel's rounding aside. */
export function columnsPastEnd(
  scroller: Pick<HTMLElement, "scrollWidth" | "clientWidth" | "scrollLeft">,
): boolean {
  const left = Math.abs(scroller.scrollLeft);
  return scroller.scrollWidth - scroller.clientWidth - left > 1;
}

/**
 * The frozen identity column's edge. It casts a shadow only once columns have
 * slid under it, since a shadow over open space reads as a seam. CSS cannot
 * know where the frozen column ends or how tall the rows are, so both are set.
 */
export function useFrozenEdge(
  body: HTMLDivElement | null,
  shownCount: number,
  dense: boolean,
) {
  const [shifted, setShifted] = useState(false);
  // The column count and the row height are triggers to re-measure, not values
  // the effect reads.
  // biome-ignore lint/correctness/useExhaustiveDependencies: trigger-only deps
  useEffect(() => {
    if (!body) {
      return;
    }
    // On the shadow, since one set on the scroller restyles every cell. Reads
    // come before writes, so no write forces a layout.
    const edge = body.querySelector<HTMLElement>(":scope > .lt-freeze");
    const table = body.querySelector(":scope > table");
    const measure = () => {
      const frozen = body.querySelector("thead .lt-identity");
      const width = frozen ? frozen.getBoundingClientRect().width : 0;
      // The rows' height, not the box's: the shade stops where the rows do.
      const rows = table ? table.getBoundingClientRect().height : 0;
      const height = Math.min(body.clientHeight, rows);
      const more = columnsPastEnd(body);
      edge?.style.setProperty("--lt-freeze", `${Math.round(width)}px`);
      edge?.style.setProperty("--lt-body", `${height}px`);
      edge?.style.setProperty("--lt-more", more ? "1" : "0");
    };
    measure();
    // Without an observer the numbers stay right for this render and stop
    // following a resize. A table is worth more than a perfect shadow.
    if (typeof ResizeObserver === "undefined") {
      return;
    }
    const observer = new ResizeObserver(measure);
    observer.observe(body);
    if (table) {
      observer.observe(table);
    }
    const frozen = body.querySelector("thead .lt-identity");
    if (frozen) {
      observer.observe(frozen);
    }
    return () => observer.disconnect();
  }, [body, shownCount, dense]);
  return {
    shifted,
    onScroll: (event: UIEvent<HTMLDivElement>) => {
      const scroller = event.currentTarget;
      const next = scroller.scrollLeft > 0;
      const more = columnsPastEnd(scroller);
      scroller
        .querySelector<HTMLElement>(":scope > .lt-freeze")
        ?.style.setProperty("--lt-more", more ? "1" : "0");
      if (next !== shifted) {
        setShifted(next);
      }
    },
  };
}
