// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// THE SHAPES A LIST'S DIALS TAKE, and the one piece of arithmetic they share.
//
// A leaf on purpose: the filter menu's value step (`listfiltervalues.tsx`) and
// the surface that opens it both need the chip, and a vocabulary living in
// either one would have that file importing its own consumer.

import type { ReactNode } from "react";

/**
 * One filter chip. Single-select by design: the list endpoints take one value
 * per filter param, so a multi-select chip would compose a query the API
 * cannot answer.
 */
export type ListChip = {
  key: string;
  label: string;
  /** The "no filter" entry, which is also how a chosen value is cleared. */
  allLabel: string;
  options: readonly { value: string; label: string }[];
  /**
   * A list long enough to need a box that narrows it by name (every colleague
   * in the workspace). Unlike `search`, every option is drawn before typing.
   */
  filterable?: boolean;
  /**
   * Query parameters another dial owns that this one cannot be combined with:
   * picking a value here removes them. The owner and team dials name rows two
   * ways, and the server refuses both at once.
   */
  excludes?: readonly string[];
  /**
   * The filter is on or off, and its one option is its own name (Stalled). The
   * applied row then names it once, with no condition or value.
   */
  flag?: boolean;
  /**
   * The heading the Filters step lists this chip under, for a list with more
   * filters than a reader scans at once. The chips arrive in their groups.
   */
  group?: string;
} & (
  | { search?: undefined; editor?: undefined; appliedName?: undefined }
  | {
      search?: undefined;
      /**
       * A value the reader types rather than picks: a range of days or of
       * money. The value step draws this instead of `options`, and it calls
       * `pick` with the value and the words the applied row shows for it.
       */
      editor: (
        value: string,
        pick: (value: string, label: string) => void,
      ) => ReactNode;
      /** What to call an applied value nobody typed in this session. */
      appliedName: string | undefined;
    }
  | {
      editor?: undefined;
      /**
       * A relation filter too large to list whole (a workspace's companies):
       * the value step searches this instead of walking `options`. The "all"
       * entry still clears the filter, and `options` stays required so a chip
       * declared without `search` needs no separate shape.
       */
      search: (
        query: string,
      ) => Promise<readonly { value: string; label: string }[]>;
      /**
       * What to call the value now applied when nobody picked it in this
       * session, one that arrived in an address. A searched chip has no
       * `options` to look it up in, so the caller reads the name and hands it
       * over (`undefined` falls back to the id). The key is required beside
       * `search`, so a chip that can be searched always says how it is read back.
       */
      appliedName: string | undefined;
    }
);

/** A saved view: a named tab whose meaning is entirely the caller's. */
export type ListView = {
  /**
   * What identifies this tab, when the caller has something steadier than its
   * name. Two saved views may share a name, so a rail keyed on the label
   * collides on the pair and React renders one of them; the label stays the
   * fallback for a rail whose tabs are a fixed set the caller wrote, where the
   * name IS the identity.
   */
  id?: string;
  label: string;
  /** Absent, the tab claims no order: picking it keeps the reader's sort. */
  sort?: string;
  filters?: Readonly<Record<string, string>>;
  /** Opens `href` instead of narrowing this list; `name` says so aloud. */
  link?: Readonly<{ href: string; name: string }>;
  /** A view the reader saved, rather than one the screen offers. */
  saved?: boolean;
};

/**
 * One attribute the sort pill can order by. ListSurface never learns what a
 * column is — the table hands it this plain list, keyed by the same server
 * sort field a column header already uses.
 */
export type SortControl = {
  /** The server sort string, e.g. `-created_at`. */
  value: string;
  onChange: (next: string) => void;
  /** The order the list opens on; absent, the server's own. */
  initial?: string;
  /** The server's own order in words, which the count line names while `value` is empty. */
  unsorted?: string;
  /** In words, the order the server keeps among rows with one sort value. */
  ties?: string;
};

/**
 * One attribute a list can be ordered by, named as the reader sees it.
 *
 * `field` is the same server sort string the matching column header sends, so
 * the menu and the header are two routes to ONE state rather than two states
 * that can disagree about what the list is ordered by.
 */
export type SortOption = {
  field: string;
  label: string;
  /** Biggest first on the opening press, as the numeric column header does. */
  numeric?: boolean;
};

/** Which way `value` orders `field`, or null when it orders something else. */
export function sortDirection(
  field: string,
  value: string,
): "asc" | "desc" | null {
  if (value === field) {
    return "asc";
  }
  return value === `-${field}` ? "desc" : null;
}

/**
 * The sort a press on `option` produces, given where it stands now.
 *
 * One function for the header and the menu both: a reader who flips a column
 * from its header and then reopens the sort menu must find the direction they
 * just chose, and two copies of this arithmetic are how the two ends up
 * disagreeing about which press descends.
 */
export function nextSortValue(
  option: Readonly<{ field: string; numeric?: boolean }>,
  direction: "asc" | "desc" | null,
): string {
  if (direction === "asc") {
    return `-${option.field}`;
  }
  if (direction === "desc") {
    return option.field;
  }
  // Unsorted, a number almost always wants its biggest value first.
  return option.numeric ? `-${option.field}` : option.field;
}

/** Which segment of a filter row currently owns the one open popover. */
export type FilterRowSegment = "cond" | "value" | "menu";

function isFilterRowSegment(value: string): value is FilterRowSegment {
  return value === "cond" || value === "value" || value === "menu";
}

/** The segment of one row the toolbar's single `openMenu` key names, if any:
 * one key, not per-row state, keeps one menu open across filter rows. */
export function openRowSegment(
  openMenu: string | null,
  key: string,
): FilterRowSegment | null {
  const prefix = `row:${key}:`;
  if (!openMenu?.startsWith(prefix)) {
    return null;
  }
  const segment = openMenu.slice(prefix.length);
  return isFilterRowSegment(segment) ? segment : null;
}

/**
 * Whether a chip's applied value only repeats what the head already states
 * (`stated`: the lit tab's filters and each pressed quick filter's). A value
 * that names its own parameter (`owner_id:<id>`) is read under that parameter.
 */
export function chipStated(
  chip: ListChip,
  value: string,
  stated: Readonly<Record<string, string>>,
): boolean {
  const split = value.indexOf(":");
  const composite =
    split > 0 && chip.options.some((option) => option.value === value);
  return composite
    ? stated[value.slice(0, split)] === value.slice(split + 1)
    : stated[chip.key] === value;
}

/**
 * Filters the screen keeps outside the list's query, offered beside the
 * list's own. A board's cuts by a deal's Home row live in the address and
 * never reach the server. `chosen` and `onChange` use the keys of `chips`.
 */
export type OwnFilters = Readonly<{
  chips: readonly ListChip[];
  chosen: Readonly<Record<string, string>>;
  onChange: (key: string, value: string) => void;
}>;

/**
 * The filters as a Filters button and a drawer rather than a row in the View
 * panel. `pinned` names the chips that stand on the toolbar as buttons of their
 * own (Owner); `own` adds the screen's filters kept outside the query.
 */
export type FilterDrawerSpec = Readonly<{
  pinned?: readonly string[];
  own?: OwnFilters;
}>;
