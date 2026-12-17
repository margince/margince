// The phone layout lays the table's own elements out as cards (listtable.css).
// A table element laid out as blocks loses its implicit ARIA roles in Chrome
// and Safari. Naming every role explicitly is the fix. The roles that read as
// redundant in the markup keep the grid announceable once the layout changes.
// biome-ignore-all lint/a11y/noRedundantRoles: display:block drops implicit table roles
// biome-ignore-all lint/a11y/useSemanticElements: the semantic element is already in use

import { type ReactNode, type RefObject, useEffect, useId } from "react";
import { opensRow } from "../lib/linkclick";
import { rememberListOrder } from "../lib/listreturn";
import { useHash } from "../lib/router";
import { AppLink } from "./applink";
import { Checkbox, type useScrollRegion } from "./atoms";
import type { ListColumn, ListSelection } from "./listcolumn";
import { type CellPlace, CellPlaceContext, cellShows } from "./listgrid.marks";
import {
  asElement,
  cellClass,
  type PhoneCell,
  phoneCells,
} from "./listgrid.phone";
import "./listgrid.css";
import { type RowFocusProps, useRowFocus } from "./listgrid.rowfocus";
import { HeaderCell, useSortStop } from "./listheader";
import { PageSelectBox, type SelectAll, SelectSlot } from "./listselection";
import type { SortControl } from "./listsurface";
import {
  CELL_ASIDE_CLASS,
  CELL_GLOSS_CLASS,
  CELL_STRIP_CLASS,
  PLACEHOLDER_ROW_CLASS,
} from "./listtable.floors";
import {
  type ColumnLayout,
  type ColumnResize,
  floorStyle,
  type useFrozenEdge,
} from "./listtable.layout";
import { sortState } from "./listtable.query";

/**
 * The selection checkbox in the identity cell. Its click is its own: it must
 * not open the row.
 */
function RowSelect<Row>({
  row,
  rowKey,
  selection,
  refusal,
}: Readonly<{
  row: Row;
  rowKey: (row: Row) => string;
  selection?: ListSelection<Row>;
  refusal: SlotRefusal;
}>) {
  if (!selection) {
    return null;
  }
  if (selection.selectable?.(row) === false) {
    return <SelectSlot {...refusal} />;
  }
  return (
    <Checkbox
      className="lt-select"
      label={selection.label(row)}
      labelHidden
      checked={selection.selected.has(rowKey(row))}
      onChange={() =>
        selection.onChange([row], !selection.selected.has(rowKey(row)))
      }
      onClick={(event) => event.stopPropagation()}
    />
  );
}

type SlotRefusal = Readonly<{ reason?: string; reasonId: string }>;

/**
 * The identity cell's own row: the selection box and the name side by side,
 * centred on each other.
 *
 * It is a row of its own because otherwise the two are an inline-grid label
 * followed by a link. A name long enough to wrap put the checkbox on a line
 * above the name it selects. That reads as a control of the row above it.
 *
 * This is for the identity cell only. Every other column returns whatever its
 * own renderer returns, blocks included. A flex `<span>` around those would
 * invent a layout contract they never asked for. It would also put a `<div>`
 * inside a `<span>`.
 */
function IdentityCell<Row>({
  row,
  rowKey,
  rowHref,
  selection,
  refusal,
  children,
}: Readonly<{
  row: Row;
  rowKey: (row: Row) => string;
  rowHref?: (row: Row) => string;
  selection?: ListSelection<Row>;
  refusal: SlotRefusal;
  children: ReactNode;
}>) {
  return (
    <span className="lt-identity-row">
      <RowSelect
        row={row}
        rowKey={rowKey}
        selection={selection}
        refusal={refusal}
      />
      {rowHref ? (
        // The identity cell is a real link. So the row opens every way a link
        // can (new tab, new window, bookmark, keyboard). Only the
        // default click is stopped from reaching the row's own handler.
        // Preventing the anchor instead would navigate the current page while
        // the new tab opens too.
        <AppLink
          className="lt-cellink"
          href={rowHref(row)}
          onClick={(event) => event.stopPropagation()}
        >
          {children}
        </AppLink>
      ) : (
        children
      )}
    </span>
  );
}

/**
 * Several pills in one cell, on the row's one line.
 *
 * It does not wrap, and that is the whole of why it exists. A cell that grows
 * a second line pushes every row below it down. A page of fifty rows then
 * stops being a scannable grid (`RowTags` states the same reason for a tag
 * strip). What does not fit ends in an ellipsis, text before badges (why, in
 * listtable.css). The reader's answer to a strip cut short is to widen the
 * column, and every other answer costs the rows their rhythm.
 *
 * A `<span>`, so a column renderer can return it wherever it returns text.
 * Offered rather than applied: the table wraps the identity cell and nothing
 * else, so a column that carries one value keeps whatever layout it returns.
 */
export function CellStrip({ children }: Readonly<{ children: ReactNode }>) {
  return <span className={CELL_STRIP_CLASS}>{children}</span>;
}

/**
 * A caption line under a figure that explains it, such as the amount it
 * converts to. It wraps at its spaces in a narrow column. So a long gloss never
 * widens the column past what its figure needs, nor the table past its box.
 */
export function CellGloss({
  children,
  title,
}: Readonly<{ children: ReactNode; title?: string }>) {
  return (
    <span className={`t-caption ${CELL_GLOSS_CLASS}`} title={title}>
      {children}
    </span>
  );
}

/**
 * A figure with what stands before it on its line, such as the faces a count
 * is about. The figure keeps the cell's end edge, and the aside raises the
 * column's floor by at most `ASIDE_FLOOR_CAP`. Past that it is cut, never the
 * figure. The figure comes first in the DOM, so a screen reader hears the
 * value before the aside.
 */
export function CellAside({
  figure,
  children,
}: Readonly<{ figure: ReactNode; children: ReactNode }>) {
  return (
    <span className="lt-beside">
      <span>{figure}</span>
      <span className={CELL_ASIDE_CLASS}>{children}</span>
    </span>
  );
}

/**
 * The scrolling body and its table: the frozen edge, the column widths and the
 * header row. The rows come in as children.
 */
export function ListGrid<Row>({
  scrollerRef,
  region,
  frozen,
  head,
  dense,
  phone,
  layout,
  shown,
  sort,
  all,
  pending,
  ticks,
  children,
}: Readonly<{
  scrollerRef: (node: HTMLDivElement | null) => void;
  region: ReturnType<typeof useScrollRegion>;
  frozen: ReturnType<typeof useFrozenEdge>;
  head: RefObject<HTMLTableElement | null>;
  dense: boolean;
  /** The rows are phone rows, which `listtable.css` keys on the table. */
  phone: boolean;
  layout: ColumnLayout & ColumnResize;
  shown: readonly ListColumn<Row>[];
  sort?: SortControl;
  /** The selection's page box, drawn in the identity column's header. */
  all?: SelectAll;
  /** The rows are loading. */
  pending: boolean;
  /** The list has a selection, so its rows take a tick or keep the box's place. */
  ticks: boolean;
  children: ReactNode;
}>) {
  const stop = useSortStop(shown, sort);
  // The header keeps the box's place wherever the rows do, so its words start
  // over the names: while the rows load, and over a page that refuses them all.
  const box = !ticks ? undefined : all?.page.shown && !pending ? (
    <PageSelectBox all={all} />
  ) : (
    <SelectSlot loading={pending} />
  );
  return (
    <div
      className={`lt-scroll${frozen.shifted ? " shifted" : ""}`}
      ref={scrollerRef}
      {...region}
      onScroll={frozen.onScroll}
    >
      {/* One element for the frozen edge's shadow. A shadow per cell starts and
          stops at each cell's box, leaving a seam at every row divider. */}
      <div className="lt-freeze" aria-hidden="true" />
      <table
        ref={head}
        className={`lt-table${dense ? " dense" : ""}${
          layout.resizing ? " is-resizing" : ""
        }${phone ? " lt-phonerows" : ""}`}
        role="table"
        // A custom property rather than `min-width`: the phone layout drops
        // this floor to lay the rows out as cards, and an inline width wins.
        style={floorStyle(layout.floor)}
      >
        {/* Under fixed layout a col wins over the cell below it, so the widths
            live here and a resized column cannot be quietly overruled. */}
        <colgroup>
          {shown.map((column) => (
            <col key={column.key} style={{ width: layout.widthOf(column) }} />
          ))}
          <col style={{ width: layout.slack }} />
        </colgroup>
        <thead role="rowgroup">
          <tr role="row">
            {shown.map((column, index) => (
              <HeaderCell
                key={column.key}
                column={column}
                sort={sort}
                state={sort ? sortState(column, sort.value) : null}
                className={cellClass(column)}
                resizable={index < shown.length - 1}
                onResizeStart={layout.onResizeStart}
                onResize={layout.onResize}
                onResizeEnd={layout.onResizeEnd}
                tabStop={stop.key === column.key}
                onStop={() => stop.set(column.key)}
                lead={column.fixed ? box : undefined}
              />
            ))}
            <td className="lt-slack" aria-hidden="true" />
          </tr>
        </thead>
        <tbody role="rowgroup">{children}</tbody>
      </table>
    </div>
  );
}

type RowProps<Row> = Readonly<{
  shown: readonly ListColumn<Row>[];
  rowKey: (row: Row) => string;
  onRowClick?: (row: Row) => void;
  rowHref?: (row: Row) => string;
  selection?: ListSelection<Row>;
  /** Phone rows: `shown` is the phone row's columns, and a cell says what `folded` gives. */
  phone: boolean;
  /** The window is narrow enough that a row folds into a labelled card. */
  folded: boolean;
}>;

/** The body's rows: placeholders while loading, then the page, the problem or the empty line. */
export function GridBody<Row>({
  rows,
  pageRows,
  pending,
  placeholders,
  problem,
  empty,
  ...row
}: RowProps<Row> &
  Readonly<{
    rows: readonly Row[];
    pageRows: readonly Row[];
    pending: boolean;
    /** How many placeholder rows stand in while `pending`: a full page's. */
    placeholders: number;
    problem?: ReactNode;
    empty: ReactNode;
  }>) {
  const colSpan = row.shown.length + 1;
  const { rowKey, rowHref, onRowClick, selection } = row;
  // Only a row a key can open or tick takes focus; any other is no target.
  const acts = (one: Row) =>
    onRowClick !== undefined ||
    (selection !== undefined && selection.selectable?.(one) !== false);
  const focus = useRowFocus<Row>({
    rows: pending ? [] : pageRows.filter(acts),
    rowKey,
    onOpen: onRowClick,
    onSelect: selection && ((one) => toggleSelected(one, rowKey, selection)),
    fromPage: true,
  });
  // A record opened from these rows steps to its neighbour in this order.
  const address = useHash();
  useEffect(() => {
    if (!pending) {
      rememberListOrder(address, rowHref ? pageRows.map(rowHref) : []);
    }
  }, [pending, pageRows, rowHref, address]);
  return (
    <>
      {pending &&
        placeholderKeys(placeholders).map((placeholder) => (
          <PlaceholderRow
            key={placeholder}
            shown={row.shown}
            phone={row.phone}
            selectable={selection !== undefined}
          />
        ))}
      {!pending &&
        pageRows.map((one) => (
          <DataRow
            key={rowKey(one)}
            row={one}
            focus={acts(one) ? focus(one) : undefined}
            {...row}
          />
        ))}
      {!pending && problem && (
        <tr className="lt-empty" role="row">
          <td colSpan={colSpan} role="cell">
            {problem}
          </td>
        </tr>
      )}
      {!pending && !problem && rows.length === 0 && (
        <tr className="lt-empty" role="row">
          <td colSpan={colSpan} role="cell">
            {empty}
          </td>
        </tr>
      )}
    </>
  );
}

/** One key per placeholder row: the rows are alike and never reorder. */
function placeholderKeys(count: number): number[] {
  return Array.from({ length: count }, (_, index) => index);
}

/**
 * One row's stand-in while the page loads. On a desktop row a selectable
 * list's box keeps its place, so the names do not shift when the rows land.
 */
function PlaceholderRow<Row>({
  shown,
  phone,
  selectable,
}: Readonly<{
  shown: readonly ListColumn<Row>[];
  phone: boolean;
  selectable: boolean;
}>) {
  const bone = <span className="skeleton lt-bone" />;
  return (
    <tr className={PLACEHOLDER_ROW_CLASS} role="row">
      {/* A phone row's placeholder: the name's line and one caption line. */}
      {(phone ? shown.slice(0, 2) : shown).map((column) => (
        <td key={column.key} role="cell">
          {column.fixed && selectable && !phone ? (
            <span className="lt-identity-row">
              <SelectSlot loading />
              {bone}
            </span>
          ) : (
            bone
          )}
        </td>
      ))}
      <td className="lt-slack" aria-hidden="true" />
    </tr>
  );
}

const phoneCell: PhoneCell = (key, place, content, className) => (
  <td key={key} role="cell" className={className} data-phone={place}>
    {content}
  </td>
);

function toggleSelected<Row>(
  row: Row,
  rowKey: (row: Row) => string,
  selection: ListSelection<Row>,
): void {
  if (selection.selectable?.(row) !== false) {
    selection.onChange([row], !selection.selected.has(rowKey(row)));
  }
}

/** One record's row. */
function DataRow<Row>({
  row,
  focus,
  shown,
  rowKey,
  onRowClick,
  rowHref,
  selection,
  phone,
  folded,
}: RowProps<Row> & Readonly<{ row: Row; focus?: RowFocusProps }>) {
  const place: CellPlace = phone ? "phone" : folded ? "card" : "table";
  const refusal = {
    reasonId: useId(),
    reason:
      selection?.selectable?.(row) === false
        ? selection.unselectableReason?.(row) || undefined
        : undefined,
  };
  const identity = (column: ListColumn<Row>) => (
    <td key={column.key} role="cell" className={cellClass(column)}>
      <IdentityCell
        row={row}
        rowKey={rowKey}
        rowHref={rowHref}
        selection={selection}
        refusal={refusal}
      >
        {phone
          ? asElement(cellShows(column, row, place))
          : cellShows(column, row, place)}
      </IdentityCell>
    </td>
  );
  return (
    <CellPlaceContext value={place}>
      <tr
        role="row"
        {...focus}
        aria-describedby={refusal.reason ? refusal.reasonId : undefined}
        className={onRowClick ? "lt-rowlink" : undefined}
        // A control in a cell (an address, a company link) acts on its own,
        // the same rule a DataTable row keeps.
        onClick={
          onRowClick
            ? (event) => {
                if (opensRow(event)) onRowClick(row);
              }
            : undefined
        }
      >
        {phone
          ? phoneCells(row, shown, identity, phoneCell)
          : shown.map((column) =>
              column.fixed ? (
                identity(column)
              ) : (
                <td
                  key={column.key}
                  role="cell"
                  className={cellClass(column)}
                  // A card on a phone has no header row, so each value carries its own label.
                  data-label={column.header}
                >
                  {cellShows(column, row, place)}
                </td>
              ),
            )}
        <td className="lt-slack" aria-hidden="true" />
      </tr>
    </CellPlaceContext>
  );
}
