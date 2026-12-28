// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type {
  FilterDrawerSpec,
  ListChip,
  ListColumn,
  ListRefusal,
  ListSelection,
  SortControl,
  ViewRow,
} from "../design-system/listtable";
import type { MessageKey } from "../i18n/en";
import type { CfObject } from "../lib/customfields.logic";
import type { Route } from "../lib/router";
import type {
  FilterSpec,
  ListState,
  QuickFilterSpec,
  SavedViewTab,
  ViewSpec,
} from "./listquery";
import type { FilterGroup } from "./listqueryviews";

/** The bound `ListTable`'s props; see the function for what it renders. */
export type ListQueryTableProps<Row> = Readonly<{
  /**
   * The page's own name, for a screen where this table is the page. Handed
   * through to the design-system surface, which documents the obligation that
   * comes with it: the screen also joins `SELF_HEADED_SCREENS`.
   */
  title?: ReactNode;
  customFieldsKind?: CfObject;
  state: ListState<Row>;
  columns: readonly ListColumn<Row>[];
  rowKey: (row: Row) => string;
  /** Row selection for a bulk action; see the design-system ListTable. */
  selection?: ListSelection<Row>;
  /**
   * A second view of the same query, rendered instead of the grid. The
   * surface keeps its search, chips, views and page-size dial. See the
   * design-system ListTable's own `body`.
   */
  body?: ReactNode;
  /** The alternate body renders its own complete-count/load-more contract. */
  bodyOwnsPaging?: boolean;
  /** The body settled with nothing in it; see the design-system table. */
  bodyEmpty?: boolean;
  /** The count for a body that pages itself; see the design-system table. */
  bodyCount?: ReactNode;
  /** What the table's count names its rows as part of (the deals pipeline). */
  countScope?: string;
  /** The server's order in words, for the count line; see `SortControl`. */
  order?: Pick<SortControl, "unsorted" | "ties">;
  /** See the design-system table's own `hideShortChrome`. */
  hideShortChrome?: boolean;
  /**
   * Where a row's record lives. One declaration drives both ways in: clicking
   * the row navigates, and the identity cell becomes a real link that opens in
   * a new tab. Declaring them separately is how the two drift apart.
   */
  rowRoute?: (row: Row) => Route;
  /** Message key for the plural noun in the empty state. */
  unit: MessageKey;
  /**
   * Names the table for the column widths and order it remembers. Defaults to
   * `unit`; two tables that share a unit pass keys of their own.
   */
  layoutKey?: string;
  chips?: readonly FilterSpec[];
  /**
   * Chips whose options are runtime record names rather than message keys:
   * the stages of a pipeline, the companies on the workspace. Already
   * translated by definition, since the server is what named them.
   */
  dataChips?: readonly ListChip[];
  /** One-press shortcuts into the chips above, in a row under the search. */
  quickFilters?: readonly QuickFilterSpec[];
  /** Headings for the Filters step, for a list with many filters. */
  filterGroups?: readonly FilterGroup[];
  views?: readonly ViewSpec[];
  /**
   * View tabs whose labels are server strings rather than message keys: the
   * reader's own saved views. Rendered after the screen's built-in presets, so
   * All/Mine/A-Z keep their positions as a saved view is added or removed.
   */
  dataViews?: readonly SavedViewTab[];
  action?: ReactNode;
  /** The head's other verbs and links, behind ⋯; see the design-system ListSurface. */
  more?: ReactNode;
  /** Why `action` is refused; see the design-system ListTable. */
  refusal?: ListRefusal;
  /** A dismissable note under the head; see the design-system ListSurface. */
  banner?: ReactNode;
  /** What this list is, for the lists that need saying. Never the screen name. */
  caption?: MessageKey;
  footer?: ReactNode;
  /** False for a list whose GET has no `q` param, e.g. /partners. */
  searchable?: boolean;
  /** What the search matches, as its placeholder ("Search name or email"). */
  searchHint?: MessageKey;
  showArchivedToggle?: boolean;
  /** A verb that is not a dial, at the toolbar's end; see `ListSurface`. */
  tools?: ReactNode;
  /** A scope picker before the search (the deals pipeline); see `Toolbar`. */
  lead?: ReactNode;
  /** Filters behind a Filters button and drawer; see `Toolbar`. */
  filterDrawer?: FilterDrawerSpec;
  /** Table or Board, at the top of the View panel; see `ListSurface`. */
  layout?: ReactNode;
  /** The screen's own dials in the View panel (a pipeline); see `ListSurface`. */
  viewRows?: readonly ViewRow[];
  /** Save view and Manage views, in the View panel's footer. */
  saveView?: ReactNode;
  /** A line under the search; see `ListSurface`. */
  notice?: ReactNode;
  /**
   * What the empty table says under its generic line, when this screen knows
   * why it is empty. Example: a filter the reader's role cannot apply.
   */
  emptyNote?: ReactNode;
  /**
   * What the empty table says in place of its generic line and Clear filters.
   * Example: a "Mine" view for a reader who owns nothing, with the way back.
   */
  emptyLine?: ReactNode;
  /** What to do next while nothing exists; see the design-system table. */
  emptyAction?: ReactNode;
  /**
   * What this list is reading, when the screen narrows it by something that
   * is neither a chip nor a filter. Passed to the surface, which resets the
   * reader to page 1 when it changes. Deals is the case: its pipeline picker
   * is screen state. So switching pipelines leaves `filters` untouched while
   * the result set changes entirely.
   */
  scopeKey?: string;
}>;
