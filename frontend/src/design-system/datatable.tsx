// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  Fragment,
  type ReactNode,
  useEffect,
  useId,
  useRef,
  useState,
} from "react";
import { opensRow } from "../lib/linkclick";
import { pointerMarks } from "../lib/pointertarget";
import { TableScroll } from "./atoms";
import { ExpanderChevron } from "./disclosure";
import { type FoldEnds, useFocusHandBack, useFold } from "./fold";
import { IconAction } from "./iconaction";
import { useRowFocus } from "./listgrid.rowfocus";
import { type SortableRows, useSortableRows } from "./sortablelist";
import "./atoms.css";
import "./datatable.css";

// The simple table, and its own file because it is a composition rather than an
// atom: a named scroll region, a header row and a row that may be a link. The
// `.table` skin it wears is atoms.css's, shared with the tables drawn by hand;
// datatable.css holds only the class this component alone emits.

export function DataTable<Row>({
  columns: ownColumns,
  rows,
  rowKey,
  rowTestId,
  onRowClick,
  rowOpens,
  detail,
  rowNote,
  label,
  bleed,
  fold,
  stickyFirst,
  reorder,
  selectedKey,
}: Readonly<{
  columns: DataTableColumn<Row>[];
  rows: Row[];
  rowKey: (row: Row) => string;
  rowTestId?: (row: Row) => string;
  /** A press on a control inside the row, or inside a popover it opened, stays that control's. */
  onRowClick?: (row: Row) => void;
  /** Which rows `onRowClick` opens; the rest take no pointer and no press. */
  rowOpens?: (row: Row) => boolean;
  /** Each row opens and closes in place; see `DataTableDetail`. */
  detail?: DataTableDetail<Row>;
  /** A line under its row: why a save was refused. Return undefined when there is
   * nothing to say; an element that renders null still draws an empty line. */
  rowNote?: (row: Row) => ReactNode;
  /** The table's name, which a scroll region around it reads from the table. */
  label: string;
  /** `TableScroll`'s `bleed`: the table spans the `Panel` it stands straight in. */
  bleed?: boolean;
  /** Below 36rem of its own width each row folds onto two lines; see `DataTableColumn.fold`. */
  fold?: boolean;
  /** `TableScroll`'s `stickyFirst`: the first column stays put while the rest scrolls. */
  stickyFirst?: boolean;
  /** The reader puts the rows in order by hand; see `DataTableReorder`. */
  reorder?: DataTableReorder<Row>;
  /** The row whose record a pane beside the table shows, by its `rowKey`. */
  selectedKey?: string;
}>) {
  const tableId = useId();
  const disclosure = useDisclosure(rows, rowKey, detail);
  const sortable = useSortableRows(rows, rowKey, reorder);
  const columns = [
    ...(reorder ? [gripColumn(reorder.header, sortable.grip)] : []),
    ...ownColumns.filter((column) => fold || column.fold !== "only"),
    ...(disclosure ? [disclosure.column] : []),
  ];
  const title = foldTitle(columns);
  // Not native semantics alone: a row laid out as flex loses its table role in Safari.
  const role = (name: string) => (fold ? name : undefined);
  const press = (row: Row) => {
    if (onRowClick) return rowOpens?.(row) === false ? undefined : onRowClick;
    return disclosure?.has(row) ? disclosure.toggleRow : undefined;
  };
  const shownRows = reorder ? sortable.shown : rows;
  // Only a row a key can open takes focus; any other is no target.
  const takesFocus = (row: Row) =>
    onRowClick !== undefined && press(row) !== undefined;
  const focus = useRowFocus({
    rows: shownRows.filter(takesFocus),
    rowKey,
    onOpen: (row) => press(row)?.(row),
  });
  return (
    <TableScroll
      label={{ labelledBy: tableId }}
      bleed={bleed}
      stickyFirst={stickyFirst}
      className={[
        fold ? "table-scroll-fold" : "",
        rowNote ? "table-scroll-noted" : "",
      ]
        .filter(Boolean)
        .join(" ")}
    >
      <table
        id={tableId}
        className={sortable.sorting ? "table is-sorting" : "table"}
        role={role("table")}
        aria-label={label}
      >
        <thead role={role("rowgroup")}>
          <tr role={role("row")}>
            {columns.map((column) => (
              <th
                key={column.key}
                className={columnClass(column)}
                role={role("columnheader")}
              >
                {column.headerHidden ? (
                  <span className="sr-only">{column.header}</span>
                ) : (
                  column.header
                )}
              </th>
            ))}
          </tr>
        </thead>
        <tbody role={role("rowgroup")}>
          {shownRows.map((row, index) => {
            const opens = press(row);
            const key = rowKey(row);
            const note = rowNote?.(row);
            const noteId = note ? `${tableId}-note-${index}` : undefined;
            const lifted = sortable.lifted === key;
            const selected = selectedKey === key;
            const sortRef = reorder ? sortable.rowRef(key) : undefined;
            const { ref: focusRef, ...rowFocus } = takesFocus(row)
              ? focus(row)
              : { ref: undefined };
            return (
              <Fragment key={key}>
                <tr
                  {...rowFocus}
                  ref={(node) => {
                    sortRef?.(node);
                    focusRef?.(node);
                  }}
                  className={rowClass(
                    opens !== undefined,
                    noteId !== undefined || disclosure?.isOpen(row) === true,
                    lifted,
                    selected,
                  )}
                  aria-current={selected ? "true" : undefined}
                  aria-describedby={noteId}
                  onClick={
                    opens
                      ? (event) => {
                          if (opensRow(event)) opens(row);
                        }
                      : undefined
                  }
                  role={role("row")}
                  data-testid={rowTestId?.(row)}
                >
                  {columns.map((column) => (
                    <td
                      key={column.key}
                      className={columnClass(column)}
                      role={role("cell")}
                      data-fold={fold ? foldPlace(column, title) : undefined}
                    >
                      {cellContent(column, row, fold === true)}
                    </td>
                  ))}
                </tr>
                {noteId && (
                  <DetailRow
                    open
                    id={noteId}
                    className={[
                      "datatable-detail datatable-note",
                      rowClass(false, false, lifted, selected),
                    ]
                      .filter(Boolean)
                      .join(" ")}
                    span={columns.length}
                    role={role}
                    render={() => note}
                  />
                )}
                {disclosure?.rendersRow(row) && (
                  <DetailRow
                    open={disclosure.isOpen(row)}
                    id={disclosure.id(row)}
                    span={columns.length}
                    role={role}
                    render={() => disclosure.render(row)}
                  />
                )}
              </Fragment>
            );
          })}
        </tbody>
      </table>
      {reorder && sortable.live}
    </TableScroll>
  );
}

/** A row that opens in place: under it with `render`, or in its own cells by `controls`. */
export type DataTableDetail<Row> = Readonly<
  {
    /** The chevron column's heading: read, never drawn. */
    header: string;
    /** The chevron's name. Name the row: a page of rows offers one chevron each. */
    toggleLabel: (row: Row) => string;
    /** A row with nothing to open draws no chevron and ignores a press. */
    has?: (row: Row) => boolean;
  } & (
    | { render: (row: Row) => ReactNode; controls?: never }
    /** The id of what the chevron opens inside the row. */
    | { controls: (row: Row) => string; render?: never }
  ) &
    /** `single`: opening a row closes the open one, in a table that holds its own rows. */
    (
      | { expanded?: never; onToggle?: never; single?: boolean }
      /** The open rows' keys, held by the caller. */
      | {
          expanded: ReadonlySet<string>;
          onToggle: (key: string) => void;
          single?: never;
        }
    )
>;

function useDisclosure<Row>(
  rows: Row[],
  rowKey: (row: Row) => string,
  detail: DataTableDetail<Row> | undefined,
) {
  const base = useId();
  const [own, setOwn] = useState<ReadonlySet<string>>(new Set());
  if (!detail) {
    return undefined;
  }
  const place = new Map(rows.map((row, index) => [rowKey(row), index]));
  const expanded = detail.expanded ?? own;
  const toggleKey =
    detail.onToggle ??
    ((key: string) =>
      setOwn((current) => {
        if (current.has(key)) {
          const next = new Set(current);
          next.delete(key);
          return next;
        }
        return new Set(detail.single ? [key] : [...current, key]);
      }));
  const has = (row: Row) => detail.has?.(row) ?? true;
  const isOpen = (row: Row) => has(row) && expanded.has(rowKey(row));
  const id = (row: Row) =>
    detail.controls?.(row) ?? `${base}-${place.get(rowKey(row))}`;
  const toggleRow = (row: Row) => toggleKey(rowKey(row));
  const column: DataTableColumn<Row> = {
    key: "datatable-toggle",
    header: detail.header,
    headerHidden: true,
    align: "end",
    fold: rows.some(has) ? "trail" : "end",
    render: (row) =>
      has(row) && (
        <IconAction
          label={detail.toggleLabel(row)}
          icon={<ExpanderChevron />}
          disclosure={{ expanded: isOpen(row), controls: id(row) }}
          onClick={() => toggleRow(row)}
        />
      ),
  };
  const render = (row: Row) => detail.render?.(row);
  const rendersRow = (row: Row) => detail.render !== undefined && has(row);
  return { column, has, isOpen, id, toggleRow, render, rendersRow };
}

// Mounted while closed so the toggle's aria-controls always resolves; its
// content only while open, and through the close.
function DetailRow({
  open,
  id,
  className = "datatable-detail",
  span,
  role,
  render,
}: Readonly<{
  open: boolean;
  id: string;
  className?: string;
  span: number;
  role: (name: string) => string | undefined;
  render: () => ReactNode;
}>) {
  const box = useRef<HTMLDivElement>(null);
  const [opener] = useState(() => pointerMarks(OPENER_HOVER));
  useFocusHandBack(id, open);
  const shown = useFold(box, open, detailEnds);
  // A detail that closes or unmounts under the pointer gets no pointerleave.
  useEffect(() => {
    if (!open) {
      opener.clear();
    }
    return opener.clear;
  }, [open, opener]);
  return (
    <tr
      className={className}
      role={role("row")}
      hidden={!shown}
      onPointerEnter={(event) =>
        opener.move(event.pointerId, openerOf(event.currentTarget))
      }
      onPointerLeave={(event) => opener.move(event.pointerId, null)}
    >
      <td colSpan={span} id={id} role={role("cell")}>
        <div ref={box} className="datatable-detail-fold">
          <div className="datatable-detail-body" inert={shown && !open}>
            {shown && render()}
          </div>
        </div>
      </td>
    </tr>
  );
}

// A row's note stands between it and its detail.
function openerOf(detail: Element): Element | null {
  const above = detail.previousElementSibling;
  return above?.classList.contains("datatable-note")
    ? above.previousElementSibling
    : above;
}

// The row a detail belongs to takes its hover ground while the pointer is on
// the detail. Not `tr:has(+ tr:hover)`: Chromium restyles the whole document
// on every hover change while any `:has()` holds `:hover`.
const OPENER_HOVER = "data-detail-hover";

const detailEnds: FoldEnds = (box) => ({
  shut: 0,
  open: box.firstElementChild?.getBoundingClientRect().height ?? 0,
});

/** `SortableRows` for a table: a leading grip on each row `can` allows, an empty cell on the rest. */
export type DataTableReorder<Row> = SortableRows<Row> &
  Readonly<{
    /** The grip column's heading: read, never drawn. */
    header: string;
  }>;

const GRIP_COLUMN = "datatable-grip";

function gripColumn<Row>(
  header: string,
  grip: (row: Row) => ReactNode,
): DataTableColumn<Row> {
  return {
    key: GRIP_COLUMN,
    header,
    headerHidden: true,
    fold: "lead",
    render: grip,
  };
}

function rowClass(
  opens: boolean,
  open: boolean,
  lifted: boolean,
  selected: boolean,
): string | undefined {
  const classes = [
    opens ? "rowlink" : "",
    open ? "datatable-open" : "",
    lifted ? "is-lifted" : "",
    selected ? "is-selected" : "",
  ];
  return classes.filter(Boolean).join(" ") || undefined;
}

export type DataTableColumn<Row> = Readonly<{
  key: string;
  header: string;
  /** The heading is read but not drawn: a column of verbs needs no word over it. */
  headerHidden?: boolean;
  render: (row: Row) => ReactNode;
  // A column of FIGURES sits against the end of its cell, heading included, so
  // the digits of every row stack into a column the eye runs down; a figure
  // set against the start is a ragged edge of different widths.
  align?: "end";
  // The column that takes the table's spare width — a bar drawn beside the
  // figures it shows. Every other column sizes to its content, so the one that
  // grows is named rather than left to the browser's guess.
  grow?: boolean;
  // Where the cell goes when a `fold` table folds. "hide" leaves sight but is
  // still read, so it must not hold a control. "lead" and "trail" keep their
  // width empty or not, so every title and every last control sits on one edge.
  // "only" is hide's mirror: absent until the table folds, then a line of its own.
  // Not ListTable's `phone`: a phone row drops a column without one, a fold keeps it.
  fold?: "title" | "end" | "hide" | "lead" | "trail" | "only";
  /** The cell once its table folds and the heading is out of sight: a bare figure says its unit. Undefined keeps the cell. */
  folded?: (row: Row) => ReactNode | undefined;
}>;

function cellContent<Row>(
  column: DataTableColumn<Row>,
  row: Row,
  fold: boolean,
): ReactNode {
  const phrase = fold ? column.folded?.(row) : undefined;
  if (phrase === undefined) return column.render(row);
  return (
    <>
      <span className="datatable-unfolded">{column.render(row)}</span>
      <span className="datatable-folded">{phrase}</span>
    </>
  );
}

function foldTitle<Row>(columns: DataTableColumn<Row>[]): string | undefined {
  const named = columns.find((column) => column.fold === "title");
  return (named ?? columns.find((column) => column.fold === undefined))?.key;
}

function foldPlace<Row>(
  column: DataTableColumn<Row>,
  title: string | undefined,
): Exclude<DataTableColumn<Row>["fold"], undefined> | "rest" {
  if (column.key === title) {
    return "title";
  }
  return column.fold === undefined || column.fold === "title"
    ? "rest"
    : column.fold;
}

// Both choices are a cell's own, so the heading and every row wear the same
// class and cannot come apart. A column of verbs (no drawn heading) sits on the
// end edge too, so the last control of every table lines up with the card's.
function columnClass<Row>(column: DataTableColumn<Row>): string | undefined {
  const classes = [
    column.align === "end" || column.headerHidden ? "datatable-end" : "",
    column.grow ? "datatable-grow" : "",
    column.key === GRIP_COLUMN ? "datatable-grip" : "",
    column.fold === "only" ? "datatable-fold-only" : "",
  ].filter(Boolean);
  return classes.length > 0 ? classes.join(" ") : undefined;
}
