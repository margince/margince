// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  createContext,
  type ReactNode,
  type RefObject,
  useContext,
  useEffect,
  useRef,
} from "react";
import { ABSENT } from "../format/absent";
import { useT } from "../i18n";
import { Skeleton } from "./atoms";
import type { ListColumn } from "./listcolumn";
import { BLANK_CELL_REPORT } from "./listgrid.report";
import { CELL_MARK_CLASS, PLACEHOLDER_ROW_CLASS } from "./listtable.floors";
import { WithheldMark } from "./rbac";

/**
 * Where a cell is drawn: a table row, a row folded into a labelled card, or a
 * phone row. A phone row says what `folded` gives in place of the cell.
 */
export type CellPlace = "table" | "card" | "phone";

/** The place of the row a mark is drawn in; outside a list row, a table's. */
export const CellPlaceContext = createContext<CellPlace>("table");

// A card or a phone row has no column for a mark to hold. Each mark asks here,
// so one a column's own component draws deep in its cell leaves itself out too.
function useMarkShown(): boolean {
  return useContext(CellPlaceContext) === "table";
}

/**
 * A cell with no value to show: a quiet dash, "Not set" to a screen reader. An
 * element, so a value that reads as the dash stays a value. `label` says why
 * it is empty when "Not set" would claim more than the reader is told.
 */
export function AbsentCell({ label }: Readonly<{ label?: string }>) {
  const t = useT();
  if (!useMarkShown()) {
    return null;
  }
  return (
    <span className={CELL_MARK_CLASS}>
      <span aria-hidden="true">{ABSENT}</span>
      <span className="sr-only">{label ?? t("field.unset")}</span>
    </span>
  );
}

/** A value this reader's role may not see: a glyph, never a blank or a dash. */
export function WithheldCell() {
  if (!useMarkShown()) {
    return null;
  }
  return <WithheldMark className={CELL_MARK_CLASS} />;
}

/** A value still on its way: a sliver the width of a short word. */
export function PendingCell() {
  const t = useT();
  if (!useMarkShown()) {
    return null;
  }
  return (
    <span className={`${CELL_MARK_CLASS} lt-pending`}>
      <Skeleton inline width="3em" height={10} label={t("list.cell.pending")} />
    </span>
  );
}

/** A cell with no value: what `cellShows` marks, and what an order puts last. */
export function isBlank(content: ReactNode): boolean {
  return (
    content === null ||
    content === undefined ||
    typeof content === "boolean" ||
    (typeof content === "string" && content.trim() === "")
  );
}

/**
 * A table cell with a value to mark never draws a blank. A card or a phone row
 * leaves an empty value out, and each mark leaves itself out there.
 */
export function cellShows<Row>(
  column: ListColumn<Row>,
  row: Row,
  place: CellPlace,
): ReactNode {
  const said = place === "phone" ? column.folded?.(row) : undefined;
  const content = said === undefined ? column.cell(row) : said;
  if (place !== "table") {
    return isBlank(content) ? null : content;
  }
  return isBlank(content) && !column.verbs ? <AbsentCell /> : content;
}

const drawsNothing = (cell: Element) =>
  cell.textContent?.trim() === "" &&
  cell.querySelector("img, svg, input, [role='img']") === null;

/**
 * The columns that drew a blank cell in a table row. Only an element that wraps
 * nothing does, since `cellShows` marks an empty value.
 */
export function blankColumns(
  table: HTMLTableElement,
  shown: readonly Pick<ListColumn<unknown>, "key" | "fixed" | "verbs">[],
): string[] {
  const blank = new Set<string>();
  for (const row of table.querySelectorAll(
    `:scope > tbody > tr:not(.${PLACEHOLDER_ROW_CLASS}, .lt-empty)`,
  )) {
    shown.forEach((column, index) => {
      const cell = row.children[index];
      if (!column.fixed && !column.verbs && cell && drawsNothing(cell)) {
        blank.add(column.key);
      }
    });
  }
  return [...blank];
}

/**
 * Names, in development and once each, a column whose cell drew a blank. A
 * folded row, a phone row among them, leaves its marks out by design.
 */
export function useBlankCellReport(
  table: RefObject<HTMLTableElement | null>,
  shown: readonly Pick<ListColumn<unknown>, "key" | "fixed" | "verbs">[],
  unit: string,
  folded: boolean,
): void {
  const told = useRef(new Set<string>());
  useEffect(() => {
    if (!import.meta.env.DEV || folded || !table.current) {
      return;
    }
    for (const key of blankColumns(table.current, shown)) {
      if (!told.current.has(key)) {
        told.current.add(key);
        console.error(
          `ListTable "${unit}": column "${key}" ${BLANK_CELL_REPORT}. Return null for an empty value, or AbsentCell, WithheldCell or PendingCell.`,
        );
      }
    }
  });
}
