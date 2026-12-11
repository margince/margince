import {
  type ReactNode,
  useEffect,
  useEffectEvent,
  useRef,
  useState,
} from "react";
import { Button } from "../design-system/atoms";
import {
  type ListChip,
  type ListColumn,
  type ListRefusal,
  type ListSelection,
  ListTable as ListSurface,
  type ViewRow,
} from "../design-system/listtable";
import { openingCase, stable } from "../format/collate";
import { useLocale, useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import type { CfObject } from "../lib/customfields.logic";
import { entryDepth } from "../lib/historydepth";
import { problemCatalogMessageOf, problemStatus } from "../lib/problem";
import {
  navigate,
  type Route,
  routeHash,
  samePage,
  useHash,
  watchAddress,
} from "../lib/router";
import { useScrollMemory } from "../lib/scrollmemory";
import {
  currentParams,
  useNarrowedFromOutside,
  useUrlParams,
} from "../lib/urlstate";
import { useListCustomFields } from "./listcustomfields";
import type {
  FilterSpec,
  ListState,
  RailView,
  SavedViewTab,
  ViewSpec,
} from "./listquery";
import {
  listPageOf,
  ownDials,
  SEARCH_DEBOUNCE_MS,
  withListPage,
} from "./listqueryparams";
import {
  chosenFor,
  pickedFilters,
  translateChip,
  translateView,
  useActiveView,
  withOpenedView,
} from "./listqueryviews";

/**
 * The list surface bound to the server query. Every screen renders the same
 * state ladder: skeletons while pending, the withheld sentence for a 403, a
 * failure with its Retry, otherwise the table. Search, sort and filters go back
 * into the ListQuery, so the server answers them.
 *
 * The empty case belongs to the table, which knows whether nothing exists yet
 * or the filters or the search excluded everything.
 */
export function ListTable<Row>({
  title,
  customFieldsKind,
  state,
  columns,
  rowKey,
  rowRoute,
  unit,
  layoutKey = unit,
  chips = [],
  dataChips = [],
  views = [],
  dataViews = [],
  action,
  refusal,
  caption,
  footer,
  searchable = true,
  showArchivedToggle = true,
  tools,
  lead,
  layout,
  viewRows,
  saveView,
  notice,
  emptyNote,
  emptyLine,
  emptyAction,
  scopeKey,
  body,
  bodyOwnsPaging = false,
  bodyEmpty,
  bodyCount,
  countScope,
  selection,
  hideShortChrome,
}: Readonly<{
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
  views?: readonly ViewSpec[];
  /**
   * View tabs whose labels are server strings rather than message keys: the
   * reader's own saved views. Rendered after the screen's built-in presets, so
   * All/Mine/A-Z keep their positions as a saved view is added or removed.
   */
  dataViews?: readonly SavedViewTab[];
  action?: ReactNode;
  /** Why `action` is refused; see the design-system ListTable. */
  refusal?: ListRefusal;
  /** What this list is, for the lists that need saying. Never the screen name. */
  caption?: MessageKey;
  footer?: ReactNode;
  /** False for a list whose GET has no `q` param, e.g. /partners. */
  searchable?: boolean;
  showArchivedToggle?: boolean;
  /** A verb that is not a dial, at the toolbar's end; see `ListSurface`. */
  tools?: ReactNode;
  /** A scope picker before the search (the deals pipeline); see `Toolbar`. */
  lead?: ReactNode;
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
  /** The screen's create verb while nothing exists; see the design-system table. */
  emptyAction?: ReactNode;
  /**
   * What this list is reading, when the screen narrows it by something that
   * is neither a chip nor a filter. Passed to the surface, which resets the
   * reader to page 1 when it changes. Deals is the case: its pipeline picker
   * is screen state. So switching pipelines leaves `filters` untouched while
   * the result set changes entirely.
   */
  scopeKey?: string;
}>): ReactNode {
  const t = useT();
  const { rows, query, setQuery, isPending, isError, error, refetch } = state;
  // The rendered page is a dial like the rest, so it comes from the address.
  // Read here rather than threaded through ListState: it is the only dial the
  // table owns by default.
  const custom = useListCustomFields<Row>(customFieldsKind, query.filters);
  const [params, setParams] = useUrlParams();
  const narrowedFromOutside = useNarrowedFromOutside(JSON.stringify(query));
  // Where the reader was in the rows, which the shell cannot remember for them.
  // A full-height list takes the overflow itself, so the page column the shell
  // watches is at zero on every one of these screens. Back then returned
  // readers to the top of a list they had scrolled a long way down. Its own
  // lane, so a record page's column and a list's rows are two separate places.
  const rowsScroller = useRef<HTMLDivElement>(null);
  useScrollMemory(rowsScroller, useHash(), { lane: "rows" });
  const [localSearch, setLocalSearch] = useState(query.q);
  // What this box last put on the wire. It tells a `q` that moved for another
  // reason apart from this box's own debounce landing.
  const committed = useRef(query.q);
  // The box's word as of the last write to it, ahead of any render. The timer
  // reads this when it fires, not the word it was armed with. Back reaches this
  // ref at `popstate`; the render that cancels the timer comes a task later,
  // and a loaded browser can run the timer first.
  const typed = useRef(query.q);
  // Which view tab is lit is read from the query, not remembered. A tab claims
  // what the list is showing. A reader who then edits a filter or a sort is no
  // longer looking at that preset. Stored, the highlight would keep claiming a
  // view the query had left. Derived, it stops matching, and comes back by
  // itself if the reader undoes the edit.
  //
  // One rail, built once. The tabs the surface renders and the tabs the
  // highlight is matched against must be the same list. Otherwise an index
  // reported by a press names a different view than the one pressed.
  const railViews: readonly RailView[] = [
    ...views.map((spec) => ({
      ...translateView(spec, t),
      // A preset is identified by its message key. The screen wrote the set,
      // so the key is unique within it. It stays the same string when the
      // label is translated or the rail is reordered. `preset:` keeps it out
      // of the uuid namespace a saved view's id lives in.
      id: `preset:${spec.label}`,
      // A preset is a sort and a set of filters over the whole live list. It
      // asks for no search and no archive, and the tab has to say so. If not,
      // it would keep claiming the list while the reader has a search typed
      // or the archive switched on.
      q: "",
      includeArchived: false,
    })),
    ...dataViews,
  ];
  const [view, pickView, openedView] = useActiveView(railViews, query, state);
  // No tab lit means the list departs from every view this rail offers.
  const changed = railViews.length > 0 && view < 0;
  // Every chip on the surface, declared and data-driven alike. The owner dial
  // is a dataChip because it names colleagues at runtime, and code that asks
  // which chips there are must see it. Reading `chips` alone once made picking
  // Unassigned send `owner=unassigned:true` instead of `unassigned=true`, and
  // the server answered the whole list.
  const allChips: readonly ListChip[] = [
    ...chips.map((chip) => translateChip(chip, t)),
    ...dataChips,
    ...custom.chips,
  ];
  // Keyed on the filters, which are what the list reads. The table treats a
  // new `chosen` identity as the reader narrowing the list and resets to
  // page 1. So this identity must change only when the answer changes.
  //
  // The filters are the true signal: the fetch reads them and nothing else.
  // So an identity that follows them resets when the rows change and never
  // otherwise. What a dial offers is presentation, and presentation must not
  // move the reader.
  // Sorted, so re-picking the same value cannot reorder the object and read as
  // a change. setFilter deletes a composite param and re-adds it. That moves
  // its insertion order without moving what it selects.
  const narrowKey = filtersKey(query.filters);
  // Rebuilt every render, so a dial shows what is chosen the moment its
  // options arrive. Nothing resets on this (`narrowKey` is the trigger), so a
  // fresh object here costs nothing.
  const chosen = chosenFor(allChips, query.filters);

  // The address moves without this screen unmounting: Back, Forward, a link to
  // the same list narrowed differently. The box has to follow it, or it shows
  // words the rows are not answering. Pressing Back out of a search left the
  // typed word in a box over the unnarrowed list it had just left.
  //
  // Only for a `q` this box did not commit itself. The ref carries what it
  // last put on the wire, so a reader mid-word is never overwritten by their
  // own debounce arriving.
  useEffect(() => {
    if (query.q !== committed.current) {
      committed.current = query.q;
      typed.current = query.q;
      setLocalSearch(query.q);
    }
  }, [query.q]);

  // A word still settling when the reader leaves must not land elsewhere:
  // on another entry (Back, Forward, a link) or a replaced page. A dial
  // this list turns keeps both. The box takes the word of the address it was
  // drawn for, which a list held by the leave question still shows.
  const dropPendingWord = useEffectEvent(() => {
    const own = ownDials(params, state.paramScope).get("q") ?? "";
    committed.current = own;
    typed.current = own;
    setLocalSearch(own);
  });
  useEffect(() => {
    let entry = { hash: globalThis.location.hash, depth: entryDepth() };
    return watchAddress(() => {
      const left =
        entryDepth() !== entry.depth ||
        !samePage(globalThis.location.hash, entry.hash);
      entry = { hash: globalThis.location.hash, depth: entryDepth() };
      if (left) {
        dropPendingWord();
      }
    });
  }, []);

  useEffect(() => {
    // Only a word the box has not committed is pending. Any other timer would
    // write a word nobody typed over an address that moved while it waited.
    if (!searchable || localSearch === committed.current) {
      return;
    }
    const timer = setTimeout(() => {
      const word = typed.current;
      if (word === committed.current) {
        return;
      }
      committed.current = word;
      // Functional, so a sort, filter or archive toggle set while the timer
      // waited survives instead of being reverted by a stale `query`.
      setQuery((prev) => (prev.q === word ? prev : { ...prev, q: word }));
    }, SEARCH_DEBOUNCE_MS);
    return () => clearTimeout(timer);
  }, [localSearch, setQuery, searchable]);

  // A failure keeps the surface: the header, the dials and the primary action
  // belong to the screen rather than to the response.
  const clearDials = () => {
    committed.current = "";
    typed.current = "";
    setLocalSearch("");
    setQuery((prev) => ({
      ...prev,
      q: "",
      sort: state.initialSort ?? "",
      filters: { ...state.initialFilters },
    }));
  };
  const status = isError ? problemStatus(error) : 0;
  const dialed =
    query.q !== "" || narrowKey !== filtersKey(state.initialFilters ?? {});
  const withheld =
    status === 403 && !dialed && rows.length === 0
      ? t("table.withheld", { unit: t(unit) })
      : undefined;
  const problem =
    isError && withheld === undefined ? (
      <ReadFailure
        error={error}
        unit={t(unit)}
        refusedDials={status === 422 || status === 403}
        onClearDials={clearDials}
        onRetry={refetch}
      />
    ) : undefined;

  // Pressing a tab pins it and restores the list state it holds. The surface
  // rewrites sort and filters; this layer rewrites the ListQuery dials the
  // surface cannot see. Search and the archived toggle are always rewritten.
  // A view describes the whole list, and a leftover would stop the tab
  // matching itself. Page size is the one dial a tab may leave unclaimed, so the reader's
  // own choice survives a tab that carries none.
  const applyViewState = (index: number) => {
    pickView(index);
    const picked = railViews[index];
    if (!picked) {
      return;
    }
    // At once, so a word still settling cannot land on the tab just picked.
    committed.current = picked.q;
    typed.current = picked.q;
    setLocalSearch(picked.q);
    setQuery((prev) => ({
      ...prev,
      q: picked.q,
      includeArchived: picked.includeArchived,
      perPage: picked.perPage ?? prev.perPage,
    }));
  };

  const setFilter = (key: string, value: string) =>
    setQuery((prev) => ({
      ...prev,
      filters: pickedFilters(allChips, prev.filters, key, value),
    }));

  return (
    <ListSurface<Row>
      title={title}
      rows={rows}
      columns={[...columns, ...custom.columns]}
      rowKey={rowKey}
      onRowClick={rowRoute ? (row) => navigate(rowRoute(row)) : undefined}
      rowHref={rowRoute ? (row) => routeHash(rowRoute(row)) : undefined}
      unit={t(unit)}
      emptyNote={emptyNote}
      emptyLine={emptyLine}
      emptyAction={emptyAction}
      action={action}
      refusal={refusal}
      caption={caption ? t(caption) : undefined}
      footer={footer}
      tools={tools}
      lead={lead}
      layout={layout}
      viewRows={viewRows}
      changed={changed}
      saveView={withOpenedView(saveView, openedView)}
      notice={notice}
      search={
        searchable
          ? {
              value: localSearch,
              answered: query.q,
              onChange: (next) => {
                typed.current = next;
                setLocalSearch(next);
                // An emptied box has no word to settle: the whole list answers now.
                if (next === "") {
                  committed.current = "";
                  setQuery((prev) =>
                    prev.q === "" ? prev : { ...prev, q: "" },
                  );
                }
              },
            }
          : undefined
      }
      sort={{
        value: query.sort,
        onChange: (next) => setQuery((prev) => ({ ...prev, sort: next })),
        initial: state.initialSort,
      }}
      chips={allChips}
      chosen={chosen}
      onChipChange={setFilter}
      views={railViews}
      activeView={view}
      narrowKey={narrowKey}
      scopeKey={scopeKey}
      onViewChange={applyViewState}
      archived={
        showArchivedToggle
          ? {
              checked: query.includeArchived,
              onChange: (next) =>
                setQuery((prev) => ({ ...prev, includeArchived: next })),
            }
          : undefined
      }
      hasMore={state.hasMore}
      hideShortChrome={hideShortChrome}
      onLoadMore={state.loadMore}
      total={state.total}
      jumped={state.jumped}
      // The page size is part of the server query. Changing it re-asks the
      // server, so it lives in the ListQuery the fetchers read their `limit`
      // from, with no second slice on top.
      perPage={query.perPage}
      onPerPage={(next) => setQuery((prev) => ({ ...prev, perPage: next }))}
      // The rendered page is in the address too, so paging through a list and
      // opening a record no longer costs the reader their place. Page one is
      // left out: every list opens there. An address that said so on arrival
      // would put a dial in front of a reader who turned nothing.
      page={listPageOf(params, state.paramScope)}
      onPage={(next) =>
        setParams(withListPage(currentParams(), next, state.paramScope))
      }
      keepsPage={narrowedFromOutside}
      bodyRef={rowsScroller}
      widthsKey={layoutKey}
      body={body}
      bodyOwnsPaging={bodyOwnsPaging}
      bodyEmpty={bodyEmpty}
      bodyCount={bodyCount}
      countScope={countScope}
      selection={selection}
      pending={isPending}
      problem={problem}
      withheld={withheld}
    />
  );
}

function filtersKey(filters: Readonly<Record<string, string>>): string {
  return JSON.stringify(
    Object.entries(filters).sort(([a], [b]) => stable(a, b)),
  );
}

/** A refusal of the list's own dials (an old link's filter) offers Clear
 *  filters, since a retry would only ask the same again. */
function ReadFailure({
  error,
  unit,
  refusedDials,
  onClearDials,
  onRetry,
}: Readonly<{
  error: unknown;
  unit: string;
  refusedDials: boolean;
  onClearDials: () => void;
  onRetry: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const cause = problemCatalogMessageOf(error, t);
  return (
    <>
      <p>
        {refusedDials
          ? t("table.dialsRefused")
          : openingCase(t("table.failed", { unit }), locale)}
      </p>
      {/* ds:ignore the cause under a headline with its own verb, a composite */}
      {cause && <p className="listquery-cause">{cause}</p>}
      <Button
        className="listquery-retry"
        onClick={refusedDials ? onClearDials : onRetry}
      >
        {refusedDials ? t("table.clearFilters") : t("common.retry")}
      </Button>
    </>
  );
}
