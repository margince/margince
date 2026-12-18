// The header cells name their roles for the reason listgrid.tsx gives.
// biome-ignore-all lint/a11y/useSemanticElements: the semantic element is already in use

import { ChevronDown } from "lucide-react";
import { type KeyboardEvent, type ReactNode, useRef, useState } from "react";
import { useT } from "../i18n";
import type { ListColumn } from "./listcolumn";
import { nextSortValue, type SortControl } from "./listsurface";
import { sortState } from "./listtable.query";

/**
 * The sortable headers are one stop in the Tab order: the column a reader
 * last stood on, else the sorted one, else the first. The arrows walk the rest.
 */
export function useSortStop<Row>(
  columns: readonly ListColumn<Row>[],
  sort: SortControl | undefined,
): { key: string | undefined; set: (key: string) => void } {
  const [last, setLast] = useState<string | null>(null);
  const sortable = sort ? columns.filter((column) => column.sort) : [];
  const key =
    sortable.find((column) => column.key === last)?.key ??
    sortable.find((column) => sort && sortState(column, sort.value))?.key ??
    sortable[0]?.key;
  return { key, set: setLast };
}

const HEADER_STEPS: Readonly<
  Record<string, "prev" | "next" | "first" | "last">
> = { ArrowLeft: "prev", ArrowRight: "next", Home: "first", End: "last" };

// Left is the previous column in a left-to-right table; a right-to-left one
// mirrors it, as its columns are.
function walkHeaders(event: KeyboardEvent<HTMLButtonElement>) {
  const step = HEADER_STEPS[event.key];
  const row = event.currentTarget.closest("tr");
  if (step === undefined || row === null) {
    return;
  }
  const stops = [...row.querySelectorAll<HTMLButtonElement>(".lt-sort")];
  const here = stops.indexOf(event.currentTarget);
  const mirrored = getComputedStyle(row).direction === "rtl";
  const forward = (step === "next") !== mirrored;
  const target =
    step === "first"
      ? stops[0]
      : step === "last"
        ? stops.at(-1)
        : stops[here + (forward ? 1 : -1)];
  event.preventDefault();
  target?.focus();
}

/**
 * The narrowest a dragged column gets. An identity cell's logo and badge fit at
 * this width and the label ends in an ellipsis. Any narrower cut the badge at
 * the cell edge.
 */
export const MIN_COLUMN_WIDTH = 96;

/**
 * What every row of a selectable list draws before the chip, box or its empty
 * place: 16px and a 12px gap (`.lt-select`). Its identity column's floor adds it.
 */
export const SELECT_PLACE = 28;

/**
 * A column header. Sortable only when the column names a server sort field,
 * so the arrow never appears on a column the API cannot order by.
 */
export function HeaderCell<Row>({
  column,
  sort,
  state,
  className,
  resizable,
  onResizeStart,
  onResize,
  onResizeEnd,
  tabStop = true,
  onStop,
  lead,
}: Readonly<{
  column: ListColumn<Row>;
  sort?: SortControl;
  state: "asc" | "desc" | null;
  className?: string;
  // False on the trailing column, which carries no divider for the grip to
  // light (`th:nth-last-child(2)` clears it) and no neighbour to take the
  // width from. A grip there drew a line against nothing.
  resizable: boolean;
  onResizeStart: () => void;
  onResize: (key: string, width: number) => void;
  onResizeEnd: () => void;
  /** This sort button is the headers' one stop in the Tab order. */
  tabStop?: boolean;
  /** Focus landed on this sort button. */
  onStop?: () => void;
  /** A control before the header's words, outside its sort button. */
  lead?: ReactNode;
}>) {
  const t = useT();
  const grip = resizable ? (
    <ResizeGrip
      onStart={onResizeStart}
      onResize={(next) => onResize(column.key, next)}
      onEnd={onResizeEnd}
    />
  ) : null;
  if (!column.sort || !sort) {
    return (
      <th className={className} role="columnheader">
        {lead}
        {/* A menu column's heading is read, never drawn: forced colours would show any ink. */}
        {column.verbs === "menu" ? (
          <span className="sr-only">{column.header}</span>
        ) : (
          <span className="lt-head-label">{column.header}</span>
        )}
        {grip}
      </th>
    );
  }
  // The same arithmetic the sort menu presses, so a reader who flips a column
  // here finds that direction there.
  const next = nextSortValue(
    { field: column.sort, numeric: column.numeric },
    state,
  );
  // Unsorted, the faint arrow on hover and focus points the way a press sorts.
  const pointing = state ?? sortState(column, next);
  return (
    <th
      className={className}
      role="columnheader"
      aria-sort={
        state === "asc"
          ? "ascending"
          : state === "desc"
            ? "descending"
            : undefined
      }
    >
      {lead}
      <button
        type="button"
        className={`lt-sort${state ? " on" : ""}`}
        aria-label={t("table.sortBy", { column: column.header })}
        // A description, not the name: the name keeps the words on screen.
        title={column.sortLabel}
        tabIndex={tabStop ? 0 : -1}
        onFocus={onStop}
        onKeyDown={walkHeaders}
        onClick={() => sort.onChange(next)}
      >
        <span className="lt-head-label">{column.header}</span>
        <ChevronDown
          size={12}
          strokeWidth={2}
          aria-hidden="true"
          className={`lt-arrow${pointing === "asc" ? " up" : ""}`}
        />
      </button>
      {grip}
    </th>
  );
}

/**
 * The handle on a column's trailing edge, dragged with a pointer.
 *
 * It draws nothing at rest. The line a reader sees between two columns is the
 * cell's own `border-right`, already there for every column. A second line
 * inset beside it read as a rendering fault rather than as an affordance.
 * The grip lights that edge on hover, and keeps it lit for the length of a
 * drag. It uses `is-dragging` rather than `:hover`, because a pointer dragged
 * past the neighbouring column is no longer over the element it is moving.
 *
 * It is hidden from assistive technology. A labelled control inside a `th`
 * joins that header's accessible name. Every column would then announce as
 * "Value, resize the Value column". A keyboard affordance here would make
 * every header read worse for the contacts who rely on the name most. The
 * Display menu already gives keyboard users control over what a table shows,
 * and a width is presentation rather than content.
 */
function ResizeGrip({
  onStart,
  onResize,
  onEnd,
}: Readonly<{
  onStart: () => void;
  onResize: (width: number) => void;
  onEnd: () => void;
}>) {
  const drag = useRef<{ startX: number; startWidth: number } | null>(null);
  const self = useRef<HTMLSpanElement>(null);
  const [dragging, setDragging] = useState(false);
  const cellWidth = (target: HTMLElement) =>
    target.closest("th")?.getBoundingClientRect().width ?? MIN_COLUMN_WIDTH;

  return (
    <span
      className={`lt-grip${dragging ? " is-dragging" : ""}`}
      ref={self}
      aria-hidden="true"
      // The grip lives inside the header button's cell; without this a drag or
      // a click on it would also sort the column it is resizing.
      onClick={(event) => event.stopPropagation()}
      onPointerDown={(event) => {
        event.stopPropagation();
        event.preventDefault();
        const target: HTMLElement = event.currentTarget;
        target.setPointerCapture(event.pointerId);
        drag.current = {
          startX: event.clientX,
          startWidth: cellWidth(target),
        };
        setDragging(true);
        onStart();
      }}
      onPointerMove={(event) => {
        const from = drag.current;
        if (!from) {
          return;
        }
        onResize(
          Math.max(
            MIN_COLUMN_WIDTH,
            from.startWidth + event.clientX - from.startX,
          ),
        );
      }}
      onPointerUp={(event) => {
        const wasDragging = drag.current !== null;
        drag.current = null;
        setDragging(false);
        event.currentTarget.releasePointerCapture(event.pointerId);
        if (wasDragging) {
          onEnd();
        }
      }}
      // A pointer cancelled mid-drag (a system gesture, a lost capture) never
      // raises pointerup. Without this the table would stay in its dragging
      // dress with nothing moving it. The state the user sees has to end
      // wherever the drag did.
      onPointerCancel={() => {
        const wasDragging = drag.current !== null;
        drag.current = null;
        setDragging(false);
        if (wasDragging) {
          onEnd();
        }
      }}
    />
  );
}
