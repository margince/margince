import { type ReactNode, useEffect, useId, useRef, useState } from "react";
import { openingCase } from "../format/collate";
import { formatNumber } from "../format/format";
import { useLocale, useT } from "../i18n";
import type { Locale } from "../i18n/locale";
import type { QuickFilter } from "./filterpills";
import { countSays, HeadActions, type PageRange } from "./listhead";
import { useCloseOnEscape, useCloseOnOutsideClick } from "./listmenu";
import type { ListSearchControl } from "./listsearch";
import {
  type FilterDrawerSpec,
  type ListChip,
  type ListView,
  nextSortValue,
  type OwnFilters,
  type SortControl,
  type SortOption,
  sortDirection,
} from "./listsurface.dials";
import { ArchivedSwitch, Toolbar, VIEW_MENU } from "./listtoolbar";
import { VIEW_BUTTON, type ViewRow, type ViewToggle } from "./listviewmenu";
import "./listtable.css";
import { Heading } from "./heading";
import { useTruncationTooltip } from "./tooltip";
import { ViewTabs } from "./viewtabs";

// The list surface's shell: header, caption and toolbar. It knows nothing of
// columns, density, paging or rows, so the pipeline board reuses it too.
//
// A view tab reports only its index. What a view MEANS — a sort, a set of
// filters, a stage — is the caller's to decide, which is what lets the board
// define views that are not a sort/filter preset at all. An index is fine to
// report a PRESS with, since it names a tab in the array just rendered; it is
// not an identity, which is why a tab carries its own `id` for the caller that
// has to remember which view is lit across a rename or an insertion.

export { Menu, useCloseOnEscape, useCloseOnOutsideClick } from "./listmenu";
export type { ViewRow, ViewToggle } from "./listviewmenu";

// The dials' vocabulary is declared in the leaf beside this file; a caller that
// has always imported it from here goes on doing so.
export {
  type FilterDrawerSpec,
  type ListChip,
  type ListView,
  nextSortValue,
  type OwnFilters,
  type SortControl,
  type SortOption,
  sortDirection,
};

/** A refused head action's sentence, and the id its verbs name it by. */
export type ListRefusal = Readonly<{ id: string; text: string }>;

/** The head's refusal for `text`, or none while nothing is refused. */
export function useListRefusal(
  text: string | undefined,
): ListRefusal | undefined {
  const id = useId();
  return text === undefined ? undefined : { id, text };
}

const EMPTY_FILTERS: Readonly<Record<string, string>> = {};
const NO_ROWS: readonly ViewRow[] = [];
const NO_TOGGLES: readonly ViewToggle[] = [];

export function ListSurface({
  title,
  bare = false,
  closed = false,
  views = [],
  activeView = 0,
  onViewChange,
  count,
  holdCount = false,
  action,
  more,
  refusal,
  caption,
  banner,
  search,
  sort,
  sortOptions = [],
  chips = [],
  chosen = EMPTY_FILTERS,
  onChipChange,
  archived,
  layout,
  viewRows = NO_ROWS,
  displayRows = NO_ROWS,
  displayToggles = NO_TOGGLES,
  changed = false,
  tools,
  lead,
  saveView,
  notice,
  quick,
  stated,
  filterDrawer,
  bulk,
  children,
  footer,
}: Readonly<{
  /**
   * The page's own name, when this surface IS the page.
   *
   * A list screen is a header row, a toolbar and rows: the name printed above
   * that card cost a whole band of a phone's screen to say one word the top
   * bar's trail had already said, and pushed the dials below the fold. Given
   * here it stands in the header it belongs to, on the line that already
   * carries the tabs and the count.
   *
   * It renders an h1, so the shell must not print one too — a screen that
   * passes this joins `SELF_HEADED_SCREENS` (app/pagemeta.ts) in the same
   * change, or the page is named twice at heading level.
   */
  title?: ReactNode;
  /**
   * No count and no toolbar, for a list with nothing to narrow. The archived
   * switch stays: the rows in hand never include archived ones.
   */
  bare?: boolean;
  /**
   * The list is withheld from this reader: no tab, count or dial, since none of
   * them could change that. The head keeps the page's name and its verbs.
   */
  closed?: boolean;
  views?: readonly ListView[];
  activeView?: number;
  onViewChange?: (index: number) => void;
  /**
   * The reader's-eye summary line: the table's range, the board's deal count.
   * Omitted when the list has nothing to say, and then no line is drawn.
   */
  count?: ReactNode;
  /**
   * The count line keeps its height, blank, while a count may be refilled: a
   * count is loading, or a narrowed list has no rows yet.
   */
  holdCount?: boolean;
  /** The one primary action for this surface, e.g. "New contact". */
  action?: ReactNode;
  /**
   * Every other head verb, and a link to a page beside the list: behind ⋯, so
   * the head shows one verb.
   */
  more?: ReactNode;
  /**
   * Why the head's action is refused: one line under the head, so the head
   * keeps one row. A refused verb names it by `refusal.id`, as `CreateAction`'s
   * `refusalId`.
   */
  refusal?: ListRefusal;
  /**
   * A standing note about what this list is, when the list needs one. The
   * screen's name is not it: the shell already says which screen you are on,
   * and repeating it here would title the surface twice.
   */
  caption?: ReactNode;
  /** A note about the whole list that the reader can dismiss, a `Callout`, under the head. */
  banner?: ReactNode;
  /** Omit for a list whose GET has no `q` param; the box is then not rendered. */
  search?: ListSearchControl;
  chips?: readonly ListChip[];
  chosen?: Readonly<Record<string, string>>;
  /** Called with "" to clear. */
  onChipChange?: (key: string, value: string) => void;
  /** Omit for a body with no server sort at all. */
  sort?: SortControl;
  /**
   * The attributes the sort menu offers. A column header stays the other route
   * to the same state — this is not its replacement, and both go through
   * `nextSortValue`, so the two cannot disagree about which press descends.
   * Empty, or without `sort`, draws no menu: a dial over an order the server
   * cannot change is a control that does nothing.
   */
  sortOptions?: readonly SortOption[];
  archived?: { checked: boolean; onChange: (next: boolean) => void };
  /** How the body is drawn (Table or Board), at the top of the View panel. */
  layout?: ReactNode;
  /** The screen's own dials, as the View panel's first rows (a pipeline). */
  viewRows?: readonly ViewRow[];
  /** The body's presentation dials, as the View panel's last rows. */
  displayRows?: readonly ViewRow[];
  /** The body's two-state dials, after Show archived in the panel's end group. */
  displayToggles?: readonly ViewToggle[];
  /** The list departs from every view it offers; View carries a dot. */
  changed?: boolean;
  /**
   * A verb that is not a dial (a company's Coverage explorer), at the end of
   * the toolbar row.
   */
  tools?: ReactNode;
  /** A scope picker before the search (the deals pipeline); see `Toolbar`. */
  lead?: ReactNode;
  /** Save view and Manage views, in the View panel's footer. */
  saveView?: ReactNode;
  /**
   * A line of its own under the search, for what the dials depend on and
   * could not get: a failed saved-views read, with its Retry.
   */
  notice?: ReactNode;
  /** One-press shortcuts into `chips`, in a row under the search. */
  quick?: readonly QuickFilter[];
  /** The filters the head states; see `Toolbar`. */
  stated?: Readonly<Record<string, string>>;
  /** Filters behind a Filters button and drawer; see `Toolbar`. */
  filterDrawer?: FilterDrawerSpec;
  /**
   * The bar of verbs over the rows ticked now, drawn in the search's row, so
   * ticking a row moves no row. A list too short for a toolbar gets one for it.
   */
  bulk?: ReactNode;
  /** The body: a scrolling table, a Kanban board, whatever this surface holds. */
  children: ReactNode;
  /** Under the body — the table's pager, or nothing at all. */
  footer?: ReactNode;
}>) {
  const [openMenu, setOpenMenu] = useState<string | null>(null);
  useCloseOnOutsideClick(() => setOpenMenu(null));
  // The View panel and its phone sheet close on Escape and hand focus back
  // themselves. A second handler here would land focus inside the sheet.
  useCloseOnEscape(openMenu === VIEW_MENU ? null : openMenu, () =>
    setOpenMenu(null),
  );
  // A list can turn short under an open panel. It keeps its toolbar until the
  // panel closes, so the panel never vanishes under the reader.
  const chromeless = closed || (bare && openMenu === null && !bulk);
  const tabs = closed ? [] : views;
  const root = useRef<HTMLDivElement>(null);
  const focused = useRef<Element | null>(null);
  useEffect(() => {
    const element = root.current;
    const remember = (event: FocusEvent) => {
      focused.current = event.target instanceof Element ? event.target : null;
    };
    element?.addEventListener("focusin", remember);
    return () => element?.removeEventListener("focusin", remember);
  }, []);
  const bulkShown = Boolean(bulk);
  const barWasShown = useRef(bulkShown);
  // The toolbar, the bare switch and the bulk bar swap whole. Focus taken with
  // one lands on what replaced it: the switch and View for each other, and the
  // search (else View) for the bulk bar.
  useEffect(() => {
    const barClosed = barWasShown.current && !bulkShown;
    barWasShown.current = bulkShown;
    const lost = focused.current;
    if (
      lost === null ||
      lost.isConnected ||
      document.activeElement !== document.body
    ) {
      return;
    }
    root.current
      ?.querySelector<HTMLElement>(rescueOf(chromeless, barClosed))
      ?.focus();
  }, [chromeless, bulkShown]);

  return (
    <div className="lt" ref={root}>
      {(!chromeless || title || tabs.length > 0 || action || more) && (
        <div className="lt-head">
          {title && (
            // Out of the tab order; a press that takes its own button away
            // hands focus here (listfocus.ts).
            <Heading size="xlarge" className="lt-title t-display" tabIndex={-1}>
              {title}
            </Heading>
          )}
          {tabs.length > 0 && (
            <ViewTabs
              views={tabs}
              activeView={activeView}
              onViewChange={onViewChange}
            />
          )}
          <div className="lt-head-end">
            {!chromeless && <HeadCount hold={holdCount}>{count}</HeadCount>}
            <HeadActions primary={action} more={more} />
          </div>
        </div>
      )}

      {refusal && (
        <p className="lt-caption t-caption" id={refusal.id}>
          {refusal.text}
        </p>
      )}
      {caption && <p className="lt-caption">{caption}</p>}
      {banner && <div className="lt-banner">{banner}</div>}

      {!chromeless && (
        <Toolbar
          search={search}
          sort={sort}
          sortOptions={sortOptions}
          chips={chips}
          chosen={chosen}
          onChipChange={onChipChange}
          archived={archived}
          layout={layout}
          viewRows={viewRows}
          displayRows={displayRows}
          displayToggles={displayToggles}
          changed={changed}
          tools={tools}
          lead={lead}
          saveView={saveView}
          notice={notice}
          quick={quick}
          stated={stated}
          filterDrawer={filterDrawer}
          bulk={bulk}
          openMenu={openMenu}
          setOpenMenu={setOpenMenu}
        />
      )}
      {chromeless && !closed && archived && (
        <div className="lt-tools">
          <ArchivedSwitch archived={archived} />
        </div>
      )}

      {children}

      {footer}
    </div>
  );
}

/** "26-50 of 1,024", as the count line and the pager both say it. */
export function rangeText(
  t: ReturnType<typeof useT>,
  locale: Locale,
  range: PageRange,
): string {
  // All three figures are magnitudes in one phrase, so they group together or
  // the line reads as two notations at once.
  const figures = {
    first: formatNumber(range.first, locale),
    last: formatNumber(range.last, locale),
    count: formatNumber(range.total, locale),
  };
  return range.more
    ? t("table.rangeLoaded", figures)
    : t("table.range", figures);
}

/**
 * What the reader is looking at: the visible range, the size of the set behind
 * it, and the ordering. Stated in words rather than left to a lone arrow, since
 * a sort applied from a saved view has no arrow to notice.
 */
export function CountLine({
  first,
  last,
  total,
  more = false,
  scope,
  sortedBy,
}: PageRange &
  Readonly<{
    /** What the counted rows belong to, when the list reads one part of a set (a pipeline). */
    scope?: string;
    sortedBy?: string;
  }>) {
  const t = useT();
  const { locale } = useLocale();
  if (!countSays(total, Boolean(sortedBy))) {
    return null;
  }
  // An empty list says why in its body: none yet, none matching, a failed read.
  // A zero here would only repeat that sentence or contradict it.
  const ranged = rangeText(t, locale, { first, last, total, more });
  const scoped = scope ? t("table.rangeIn", { range: ranged, scope }) : ranged;
  const counted = total === 0 ? "" : scoped;
  const order = sortedBy
    ? t("table.sortedBy", { column: sortedBy })
    : undefined;
  // The surface owns the count's placement; this only says what it reads.
  //
  // The comma joins two clauses and is written only when there are two: with the
  // count withheld it had nothing on its left, and the line opened on a piece of
  // punctuation.
  return (
    <>
      {counted}
      {order && (counted ? `, ${order}` : openingCase(order, locale))}
    </>
  );
}

/**
 * The count sentence: the one thing on the header row that gives way, since the
 * tabs and verbs are what a reader presses (listtable.css `.lt-head-end`). It
 * arrives as a node, so the truncation tip reads the words the node rendered.
 */
function HeadCount({
  hold,
  children,
}: Readonly<{ hold: boolean; children: ReactNode }>) {
  const says =
    children !== undefined && children !== null && children !== false;
  // A first load holds the line, since most lists have rows to count.
  const [held, setHeld] = useState(true);
  if (!hold && held !== says) {
    setHeld(says);
  }
  const [text, setText] = useState("");
  const { ref, trigger, tip } = useTruncationTooltip<HTMLSpanElement>(text);
  useEffect(() => setText(ref.current?.textContent ?? ""));
  if (!says && !(hold && held)) {
    return null;
  }
  return (
    <span className="lt-count" ref={ref} {...trigger}>
      {children}
      {tip}
    </span>
  );
}

function rescueOf(chromeless: boolean, barClosed: boolean): string {
  if (chromeless) return ".lt-tools .lt-vtoggle";
  return barClosed
    ? `.lt-tools .lt-search-input, .lt-tools ${VIEW_BUTTON}`
    : `.lt-tools ${VIEW_BUTTON}`;
}
