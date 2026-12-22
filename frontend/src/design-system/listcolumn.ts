import type { ReactNode } from "react";
import type { ColumnKind } from "./listtable.sizes";

/** An order in words, each way: a creation date reads "newest first". */
export type SortWords = Readonly<{ asc: string; desc: string }>;

/** A phone-only column needs a phone place, or it would never be drawn. */
type PhonePlacement =
  | {
      /**
       * Its place in a phone row: "end" closes the name's line (the first declared wins),
       * "caption" is a fact under the name. A list that places no column keeps the labelled card.
       * Not DataTable's `fold`: a fold keeps a column without one on line two, a phone row drops it.
       */
      phone?: "end" | "caption";
      phoneOnly?: undefined;
    }
  | {
      phone: "end" | "caption";
      /** Drawn in phone rows alone: no desktop column, tick, width or place in the order. */
      phoneOnly: true;
    };

export type ListColumn<Row> = PhonePlacement & {
  key: string;
  header: string;
  cell: (row: Row) => ReactNode;
  /**
   * The server sort field behind this column. Its presence makes the header
   * clickable. A column the API cannot order by stays inert, rather than
   * offering a control that would silently do nothing.
   */
  sort?: string;
  /** What the sort orders by, where the header alone does not say it. */
  sortLabel?: string;
  /** The count line's words for this order, where they say more than "sorted by" the header. */
  sortWords?: SortWords;
  /**
   * The value the server orders by, where the cell can show nothing for a value
   * that still sorts among the rest. Only null or undefined sorts last.
   */
  sortValue?: (row: Row) => string | number | null | undefined;
  /** Right-aligns, and makes the first sort click descending. */
  numeric?: boolean;
  /**
   * Exempt from the Display menu's column list, and the card heading on a
   * phone. The identity column has to stay: it is what makes a row
   * recognisable.
   */
  fixed?: boolean;
  /**
   * This column holds the row's verbs, sized by its buttons rather than by a
   * share of the width. A verb read in half cannot be used. "menu" is one "…"
   * trigger, whose header only assistive technology reads.
   */
  verbs?: boolean | "menu";
  /**
   * What the column holds, where that sets its width. Width past a date's or
   * a name's length is wasted, and an email tells rows apart, so it grows first.
   * `longName` is an identity whose names run long, such as a deal's title.
   */
  holds?: ColumnKind;
  /** Starts unticked in the Display menu: offered rather than drawn. */
  initiallyHidden?: boolean;
  /**
   * Starts unticked while the table is too narrow for the columns it shows, so
   * it does not scroll sideways. The lowest number gives way first, and the
   * later column within one number. A column the reader ticked never does.
   */
  narrowHidden?: number;
  /**
   * What the cell says in a phone row, the identity's included: `null` says
   * nothing, so the fact and its separator go; `undefined` keeps the cell.
   */
  folded?: (row: Row) => ReactNode | undefined;
};

export type ListSelection<Row> = {
  /** Keys (rowKey) of the selected rows. */
  selected: ReadonlySet<string>;
  /** Tick or untick these rows. `useRowSelection` holds a selection that keeps the rules. */
  onChange: (rows: readonly Row[], selected: boolean) => void;
  /** The checkbox's accessible name for a row, e.g. "Select Anna Weber". */
  label: (row: Row) => string;
  /**
   * Rows the verbs cannot act on carry no checkbox, only its empty slot, so
   * every name starts on one edge. Default: every row.
   */
  selectable?: (row: Row) => boolean;
  /** Why a row has no checkbox: the slot's tip, and the row's description. */
  unselectableReason?: (row: Row) => string;
  /** The bulk bar: the count and the verbs. Rendered while anything is selected. */
  bar: ReactNode;
  /**
   * The most rows one selection holds: what one bulk change takes. "Select
   * all" reads the list's next pages until it holds every row or this many.
   */
  limit?: number;
};
