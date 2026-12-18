// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The server-backed query dials of a list table: search, sort, filter chips and
// saved views. The table reports each change upward and the caller re-reads.

import type { ListColumn } from "./listcolumn";
import { isBlank } from "./listgrid.marks";
import {
  type ListChip,
  type ListView,
  type OwnFilters,
  type SortControl,
  type SortOption,
  sortDirection,
} from "./listsurface";

/** The column fields the sort controls read. */
export type SortableColumn = Readonly<{
  header: string;
  sort?: string;
  sortLabel?: string;
  numeric?: boolean;
}>;

/** How the header, the sort menu and the count line name a column's order. */
export function sortName(column: SortableColumn): string {
  return column.sortLabel ?? column.header;
}

/** The dials a list table hands to its surface, as the caller passed them. */
export type QueryDials = Readonly<{
  search?: {
    value: string;
    answered?: string;
    onChange: (next: string) => void;
  };
  sort?: SortControl;
  chips: readonly ListChip[];
  chosen: Readonly<Record<string, string>>;
  onChipChange?: (key: string, value: string) => void;
  views: readonly ListView[];
  onViewChange?: (index: number) => void;
  scopeKey: string;
  filteredBy?: readonly string[];
  /** Filters the screen keeps outside the query, which Clear empties too. */
  own?: OwnFilters;
}>;

/** Is this column the one currently sorted, and which way? */
export function sortState(
  column: { sort?: string },
  value: string,
): "asc" | "desc" | null {
  return column.sort ? sortDirection(column.sort, value) : null;
}

/**
 * Every orderable column, the hidden ones too. A reader who hid a column to
 * fit a phone can still order by it, and the menu is the only route left.
 */
export function sortOptionsOf(
  columns: readonly SortableColumn[],
): readonly SortOption[] {
  return columns.flatMap((column) =>
    column.sort
      ? [
          {
            field: column.sort,
            label: sortName(column),
            numeric: column.numeric,
          },
        ]
      : [],
  );
}

/** The order a count line names: a sorted column, or the order in words. */
export type ListOrder = Readonly<{ column: string } | { words: string }>;

/**
 * The order the rows are in, as the count line names it. An absent value sorts
 * last, so a first row without one means no row has one. The rows then stand
 * in the server's order for ties rather than in the column's.
 */
export function orderOf<Row>(
  columns: readonly OrderedColumn<Row>[],
  sort: SortControl | undefined,
  first: Row | undefined,
): ListOrder | undefined {
  if (!sort) {
    return undefined;
  }
  const column = sortedColumn(columns, sort);
  if (!column) {
    return sort.value === "" ? wordsOf(sort.unsorted) : undefined;
  }
  if (sort.ties && first !== undefined && sortsLast(column, first)) {
    return { words: sort.ties };
  }
  const direction = sortState(column, sort.value);
  if (column.sortWords && direction) {
    return { words: column.sortWords[direction] };
  }
  return { column: sortName(column) };
}

type OrderedColumn<Row> = SortableColumn &
  Pick<ListColumn<Row>, "cell" | "sortWords" | "sortValue">;

// A blank cell stands for an absent value unless the column says what it sorts by.
function sortsLast<Row>(column: OrderedColumn<Row>, row: Row): boolean {
  return column.sortValue
    ? column.sortValue(row) == null
    : isBlank(column.cell(row));
}

function wordsOf(words: string | undefined): ListOrder | undefined {
  return words === undefined ? undefined : { words };
}

/** The column the server orders by. */
function sortedColumn<Column extends SortableColumn>(
  columns: readonly Column[],
  sort: SortControl | undefined,
): Column | undefined {
  if (!sort) {
    return undefined;
  }
  return columns.find((column) => sortState(column, sort.value) !== null);
}

/**
 * Whether a dial the reader can clear is narrowing the set. A view is not one
 * by itself, since applying it writes its filters into `chosen`. Show archived
 * widens the set, so it is not one either.
 */
function searchOrFilter(dials: QueryDials): boolean {
  return Boolean(dials.search?.value) || narrowingFilters(dials).length > 0;
}

/** Whether anything cuts the set down, a screen's own scope included. */
export function narrowedBy(dials: QueryDials): boolean {
  return searchOrFilter(dials) || Boolean(dials.scopeKey);
}

function narrowingFilters(dials: QueryDials): readonly string[] {
  return (
    dials.filteredBy ??
    Object.keys(dials.chosen).filter((key) => Boolean(dials.chosen[key]))
  );
}

/**
 * Why a settled list holds no rows, which picks its sentence and its verb. A
 * scope the count line names is no narrowing ("No deals in Sales yet").
 */
export type EmptyCause = "none" | "filtered" | "searched" | "scoped";

export function emptyCauseOf(
  dials: QueryDials,
  scopeNamed: boolean,
): EmptyCause {
  if (narrowingFilters(dials).length > 0) return "filtered";
  if (searchedFor(dials)) return "searched";
  if (dials.scopeKey && !scopeNamed) return "scoped";
  return "none";
}

/** The words the rows answer, ahead of the box's while a word settles. */
export function searchedFor(dials: QueryDials): string {
  return dials.search?.answered ?? dials.search?.value ?? "";
}

function filterKeys(dials: QueryDials, extra: readonly string[] = []) {
  return new Set([
    ...dials.chips.map((chip) => chip.key),
    ...Object.keys(dials.chosen),
    ...extra,
  ]);
}

/**
 * Clears whatever narrows the list, not only what a chip names. A filter that
 * a view applied without a chip is still one the reader wants gone.
 */
export function clearAll(dials: QueryDials) {
  dials.search?.onChange("");
  for (const key of filterKeys(dials, dials.filteredBy)) {
    dials.onChipChange?.(key, "");
  }
  for (const chip of dials.own?.chips ?? []) {
    if (dials.own?.chosen[chip.key]) dials.own.onChange(chip.key, "");
  }
  dials.onViewChange?.(0);
}

/**
 * Applies a saved view. Every filter is rewritten, not merged, since a view
 * describes the whole filter state. The keys include the view's own, because
 * a view may narrow by something no chip offers, such as a minimum score.
 */
export function applyView(dials: QueryDials, index: number) {
  dials.onViewChange?.(index);
  const view = dials.views[index];
  if (dials.sort && (view === undefined || view.sort !== undefined)) {
    dials.sort.onChange(view?.sort ?? "");
  }
  for (const key of filterKeys(dials, Object.keys(view?.filters ?? {}))) {
    dials.onChipChange?.(key, view?.filters?.[key] ?? "");
  }
}

// A narrowed list with no rows may get its count back with the next answer.
// A body that owns its paging says its own count, so none is held for it.
export function holdsCount(
  bodyOwnsPaging: boolean,
  pending: boolean,
  dials: QueryDials,
  rows: number,
): boolean {
  return !bodyOwnsPaging && (pending || (narrowedBy(dials) && rows === 0));
}
