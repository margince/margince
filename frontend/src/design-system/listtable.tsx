import { type ReactNode, useCallback, useMemo, useRef, useState } from "react";
import { AnsweredSearch } from "./answeredsearch";
import { EmptyState, useScrollRegion } from "./atoms";
import type { ListSelection } from "./listcolumn";
import {
  headCount,
  type PageRange,
  settledWithoutRows,
  tallyOf,
} from "./listhead";
import { ListSurface } from "./listsurface";
import {
  useAvailableWidth,
  useColumnWidths,
  useFrozenEdge,
} from "./listtable.layout";
import {
  orderedColumns,
  useColumnDisplay,
  useColumnOrder,
} from "./listtable.order";
import { fitsOnePage, usePaging } from "./listtable.paging";
import {
  applyView,
  clearAll,
  emptyCauseOf,
  holdsCount,
  narrowedBy,
  orderOf,
  type QueryDials,
  searchedFor,
  sortOptionsOf,
} from "./listtable.query";
import { crowdedOut } from "./listtable.sizes";
import { Pager } from "./pager";
import "./listtable.css";
import { ListBulkBar, useSelectAll } from "./listselection";

export type {
  FilterDrawerSpec,
  ListChip,
  ListRefusal,
  ListView,
  OwnFilters,
  SortControl,
  SortOption,
  ViewRow,
} from "./listsurface";
export { useListRefusal } from "./listsurface";
export { widthWorthAdopting } from "./listtable.layout";
export { narrowingSignature } from "./listtable.paging";

// The list surface: one component owning the header, the controls, the rows and
// the footer of a record list, so the dials read as belonging to the data they
// act on rather than floating above it.
//
// The query dials are CONTROLLED and server-backed — search, sort and filters
// are reported upward and the caller re-reads the list. Only presentation is
// local state: which columns are shown, how tight the rows are, and which saved
// view is selected. That split is the whole design. A table that quietly sorted
// its own page would be lying about the other pages, and this list is a keyset
// cursor over a set larger than what is loaded.
//
// Generic on purpose: nothing here knows what a CRM record is, which is why
// contacts, companies, leads, deals, products and partners share it.
import { useDisplayRows } from "./listdisplaymenu";
import { GridBody, ListGrid } from "./listgrid";
import { EmptyRow } from "./listgrid.empty";
import { useBlankCellReport } from "./listgrid.marks";
import { useDrawnColumns } from "./listgrid.phone";
import type { ListTableProps } from "./listtable.props";

export type { ListColumn, ListSelection } from "./listcolumn";
export { CellAside, CellGloss, CellStrip } from "./listgrid.cells";
export { AbsentCell, PendingCell, WithheldCell } from "./listgrid.marks";
export { ListName } from "./listname";

const EMPTY_FILTERS: Readonly<Record<string, string>> = {};

export function ListTable<Row>({
  title,
  bodyCount,
  countScope,
  rows,
  columns: declared,
  rowKey,
  onRowClick,
  rowHref,
  unit,
  emptyNote,
  emptyLine,
  emptyAction,
  search,
  sort,
  chips = [],
  chosen = EMPTY_FILTERS,
  narrowKey,
  filteredBy,
  onChipChange,
  archived,
  views = [],
  activeView = 0,
  onViewChange,
  scopeKey = "",
  action,
  more,
  refusal,
  caption,
  banner,
  footer,
  hasMore = false,
  onLoadMore,
  hideShortChrome = false,
  total: serverTotal,
  jumped,
  perPage: controlledPerPage,
  onPerPage,
  page: controlledPage,
  onPage,
  keepsPage,
  bodyRef,
  pending: rowsPending = false,
  problem,
  withheld,
  widthsKey,
  tools,
  lead,
  layout: viewLayout,
  viewRows,
  changed,
  saveView,
  notice,
  quick,
  stated,
  filterDrawer,
  body,
  bodyOwnsPaging = false,
  bodyEmpty = false,
  selection,
}: ListTableProps<Row>) {
  const scroller = useRef<HTMLDivElement>(null);
  // The width observer re-attaches when the scroller comes or goes.
  const drawsOwnTable = body === undefined || body === null;
  const available = useAvailableWidth(scroller, drawsOwnTable);
  const offered = useMemo(
    () => declared.filter((column) => !column.phoneOnly),
    [declared],
  );
  const display = useColumnDisplay(offered, widthsKey, (choices) =>
    crowdedOut(offered, available, choices),
  );
  const crowded = display.givenWay;
  // Each derived list keeps its identity across a render that changed only the
  // widths, so the rows below skip that render (`gridBody`).
  const columns = useMemo(() => {
    const out = new Set(crowded.split(" "));
    return offered.map((column) =>
      out.has(column.key) ? { ...column, initiallyHidden: true } : column,
    );
  }, [offered, crowded]);
  const order = useColumnOrder(widthsKey);
  const placed = useMemo(
    () => orderedColumns(columns, order.order),
    [columns, order.order],
  );
  // The node as state too: the grid mounts after the empty state or a board,
  // and the frozen edge has to measure it then.
  const [scrollerNode, setScrollerNode] = useState<HTMLDivElement | null>(null);
  const scrollerRef = useCallback(
    (node: HTMLDivElement | null) => {
      scroller.current = node;
      if (bodyRef) bodyRef.current = node;
      setScrollerNode(node);
    },
    [bodyRef],
  );
  const head = useRef<HTMLTableElement>(null);
  const { phone, folded, shown } = useDrawnColumns(
    declared,
    placed,
    display.hidden,
  );
  const layout = useColumnWidths(
    shown,
    widthsKey,
    head,
    available,
    selection !== undefined,
  );
  useBlankCellReport(head, shown, unit, folded);
  // The body is where this surface hides columns, so it is the body that has
  // to be reachable. Named by the noun the count line uses.
  const region = useScrollRegion(scroller, unit);
  const dials: QueryDials = useMemo(
    () => ({
      search,
      sort,
      chips,
      chosen,
      onChipChange,
      views,
      onViewChange,
      scopeKey,
      filteredBy,
    }),
    [
      search,
      sort,
      chips,
      chosen,
      onChipChange,
      views,
      onViewChange,
      scopeKey,
      filteredBy,
    ],
  );
  const paging = usePaging(
    {
      rows,
      page: controlledPage,
      onPage,
      perPage: controlledPerPage,
      onPerPage,
      hasMore,
      onLoadMore,
      total: serverTotal,
      jumped,
      reachAsked: !bodyOwnsPaging,
      keepsPage,
      pending: rowsPending,
    },
    {
      search: search?.value,
      narrowKey,
      chosen,
      sort: sort?.value,
      archived: archived?.checked,
      scopeKey,
    },
    scroller,
  );
  const { pending } = paging;
  const all = useSelectAll({
    rows,
    pageRows: paging.pageRows,
    rowKey,
    selection,
    hasMore,
    onLoadMore,
    failed: problem != null,
    total: serverTotal,
  });
  const frozen = useFrozenEdge(scrollerNode, shown.length, display.dense);
  const displayDials = useDisplayRows({
    optional: phone ? [] : placed.filter((column) => !column.fixed),
    declared: columns.flatMap((column) => (column.fixed ? [] : [column.key])),
    onReorder: order.onReorder,
    ...display,
  });
  const short =
    hideShortChrome &&
    !pending &&
    !narrowedBy(dials) &&
    archived?.checked !== true &&
    fitsOnePage(rows, serverTotal, hasMore);
  const emptyRow = useMemo(
    () => (
      <EmptyRow
        unit={unit}
        cause={emptyCauseOf(dials, countScope !== undefined)}
        searched={searchedFor(dials)}
        scope={countScope}
        onClear={() => clearAll(dials)}
        onClearSearch={() => dials.search?.onChange("")}
        create={emptyAction}
        line={emptyLine}
        emptyNote={emptyNote}
      />
    ),
    [unit, dials, countScope, emptyAction, emptyLine, emptyNote],
  );
  // Memoized so a width change re-renders the colgroup and header, not the rows.
  const gridBody = useMemo(
    () => (
      <GridBody
        rows={rows}
        pageRows={paging.pageRows}
        shown={shown}
        rowKey={rowKey}
        onRowClick={onRowClick}
        rowHref={rowHref}
        selection={selection}
        phone={phone}
        folded={folded}
        pending={pending}
        placeholders={paging.perPage}
        problem={problem}
        empty={emptyRow}
      />
    ),
    [
      rows,
      paging.pageRows,
      shown,
      rowKey,
      onRowClick,
      rowHref,
      selection,
      phone,
      folded,
      pending,
      paging.perPage,
      problem,
      emptyRow,
    ],
  );
  const onScreen: PageRange = {
    first: paging.from + 1,
    last: paging.from + paging.pageRows.length,
    total: serverTotal ?? rows.length,
    // "Loaded" is the caveat for a number the client counted itself; an exact
    // total needs none.
    more: hasMore && serverTotal === undefined,
  };
  const gridDials = gridDisplayDials(displayDials, bodyOwnsPaging, phone);
  const emptyBlock = <EmptyBlock>{emptyRow}</EmptyBlock>;
  // Another body stands in for the grid: its rows cannot be seen or unticked.
  const ticked = drawsOwnTable && holdsTicks(selection);
  const noRows = settledWithoutRows({
    bodyOwnsPaging,
    bodyEmpty,
    failed: problem != null,
    pending,
    rows: rows.length,
  });

  if (withheld != null) {
    return (
      <ListSurface
        title={title}
        closed
        action={action}
        more={more}
        refusal={refusal}
        caption={caption}
      >
        <EmptyBlock>{withheld}</EmptyBlock>
      </ListSurface>
    );
  }

  return (
    <ListSurface
      title={title}
      views={views}
      activeView={activeView}
      onViewChange={(index) => applyView(dials, index)}
      bare={short}
      count={headCount(
        noRows,
        bodyOwnsPaging,
        bodyCount,
        tallyOf(
          onScreen,
          unit,
          countScope,
          orderOf(columns, sort, rows[0]),
          pending,
        ),
      )}
      holdCount={holdsCount(bodyOwnsPaging, pending, dials, rows.length)}
      action={action}
      more={more}
      refusal={refusal}
      caption={caption}
      banner={banner}
      search={search}
      sort={sort}
      sortOptions={sortOptionsOf(columns)}
      chips={chips}
      chosen={chosen}
      onChipChange={onChipChange}
      archived={archived}
      layout={viewLayout}
      viewRows={viewRows}
      displayRows={gridDials.rows}
      displayToggles={gridDials.toggles}
      changed={changed}
      tools={tools}
      lead={lead}
      saveView={saveView}
      notice={notice}
      quick={quick}
      stated={stated}
      filterDrawer={filterDrawer}
      bulk={ticked && <ListBulkBar selection={selection} all={all} />}
      footer={
        <>
          {footer && <div className="lt-agg">{footer}</div>}
          {!bodyOwnsPaging && !short && !noRows && (
            <Pager
              current={paging.current}
              lastPage={paging.lastPage}
              endKnown={paging.endKnown}
              asked={paging.asked}
              hasMore={hasMore}
              perPage={paging.perPage}
              range={onScreen}
              onGoto={paging.goto}
              onPerPage={paging.setPerPage}
            />
          )}
        </>
      }
    >
      {short && !problem && rows.length === 0 ? (
        emptyBlock
      ) : body != null ? (
        <AnsweredSearch.Provider value={search?.answered}>
          <StatedBody
            problem={problem}
            empty={bodyEmpty && emptyBlock}
            rows={rows.length}
          >
            {body}
          </StatedBody>
        </AnsweredSearch.Provider>
      ) : (
        <ListGrid
          scrollerRef={scrollerRef}
          region={region}
          frozen={frozen}
          head={head}
          dense={display.dense}
          phone={phone}
          layout={layout}
          shown={shown}
          sort={sort}
          all={all}
          pending={pending}
          ticks={selection !== undefined}
        >
          {gridBody}
        </ListGrid>
      )}
    </ListSurface>
  );
}

/** A body that is one sentence: an empty, failed or withheld list. */
function EmptyBlock({ children }: Readonly<{ children: ReactNode }>) {
  return (
    <div className="lt-emptyline">
      <EmptyState>{children}</EmptyState>
    </div>
  );
}

// Both dials describe the grid, and a body that draws its own presentation
// would show controls that do nothing. A phone draws each row as a card, which
// Compact cannot tighten.
function gridDisplayDials(
  dials: ReturnType<typeof useDisplayRows>,
  bodyOwnsPaging: boolean,
  phone: boolean,
): Partial<ReturnType<typeof useDisplayRows>> {
  if (bodyOwnsPaging) return {};
  return phone ? { rows: dials.rows } : dials;
}

function holdsTicks<Row>(
  selection: ListSelection<Row> | undefined,
): selection is ListSelection<Row> {
  return selection !== undefined && selection.selected.size > 0;
}

// A body's failure is said once above it; with no rows in hand it stands alone.
function StatedBody({
  problem,
  empty,
  rows,
  children,
}: Readonly<{
  problem?: ReactNode;
  empty: ReactNode;
  rows: number;
  children: ReactNode;
}>) {
  if (problem == null) {
    return (
      <>
        {empty}
        {children}
      </>
    );
  }
  return (
    <>
      <EmptyBlock>{problem}</EmptyBlock>
      {rows > 0 && children}
    </>
  );
}
