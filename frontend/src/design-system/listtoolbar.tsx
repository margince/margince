import { type ReactNode, useRef, useState } from "react";
import { type Translator, useT } from "../i18n";
import { useFoldedViewport, useViewportUnder } from "../lib/viewport";
import { type QuickFilter, QuickFilters } from "./filterpills";
import { FilterRow, FilterStep } from "./listfilter";
import { FilterDials } from "./listfilterdials";
import { ListSearch, type ListSearchControl } from "./listsearch";
import { SortStep, sortSummary } from "./listsort";
import {
  chipStated,
  type FilterDrawerSpec,
  type ListChip,
  type OwnFilters,
  openRowSegment,
  type SortControl,
  type SortOption,
} from "./listsurface.dials";
import {
  ListViewMenu,
  ToggleRow,
  type ViewRow,
  type ViewToggle,
} from "./listviewmenu";

export const VIEW_MENU = "view";

// Under a tablet's 768px the Table and Board switch sits in View.
const LAYOUT_IN_PANEL_MAX_WIDTH = 767;

const ROWS_BESIDE_SEARCH = 1;

const toolsClass = (drawer: FilterDrawerSpec | undefined) =>
  drawer ? "lt-tools lt-tools-drawer" : "lt-tools";

const NOTHING_STATED: Readonly<Record<string, string>> = {};

// The applied row for Show archived; no filter parameter carries this name.
const ARCHIVED_ROW = "include_archived";

export function Toolbar({
  search,
  sort,
  sortOptions,
  chips,
  chosen,
  onChipChange,
  archived,
  layout,
  viewRows,
  displayRows,
  displayToggles,
  changed,
  tools,
  lead,
  saveView,
  notice,
  quick = [],
  stated = NOTHING_STATED,
  bulk,
  filterDrawer,
  openMenu,
  setOpenMenu,
}: Readonly<{
  search?: ListSearchControl;
  sort?: SortControl;
  sortOptions: readonly SortOption[];
  chips: readonly ListChip[];
  chosen: Readonly<Record<string, string>>;
  onChipChange?: (key: string, value: string) => void;
  archived?: Archived;
  layout?: ReactNode;
  viewRows: readonly ViewRow[];
  displayRows: readonly ViewRow[];
  displayToggles: readonly ViewToggle[];
  changed: boolean;
  tools?: ReactNode;
  lead?: ReactNode;
  saveView?: ReactNode;
  notice?: ReactNode;
  quick?: readonly QuickFilter[];
  /** What the head already says; an applied row that only repeats it is not drawn. */
  stated?: Readonly<Record<string, string>>;
  /** The bulk bar, drawn in place of the search's row while rows are ticked. */
  bulk?: ReactNode;
  /** Filters behind a Filters button and drawer instead of a View panel row. */
  filterDrawer?: FilterDrawerSpec;
  openMenu: string | null;
  setOpenMenu: (next: string | null) => void;
}>) {
  const t = useT();
  // From 768px up the switch has room beside the search. There a reader sees
  // which of the two they are on; under it, it waits in View.
  const layoutInRow = !useViewportUnder(LAYOUT_IN_PANEL_MAX_WIDTH);
  const { every, held, change } = withOwnFilters(
    chips,
    chosen,
    onChipChange,
    filterDrawer?.own,
  );
  const pinned = filterDrawer?.pinned ?? [];
  const applied = every.filter((chip) => held[chip.key]);
  // A pinned filter names its value on its own button, so no row repeats it.
  const unpinned = applied.filter((chip) => !pinned.includes(chip.key));
  const allRows = drawnRows(unpinned, held, stated, archived, t);
  // The toolbar's line has room for one row; the drawer holds them all.
  const drawn = allRows.slice(0, filterDrawer ? ROWS_BESIDE_SEARCH : undefined);
  const panelLayout = layoutInRow ? undefined : layout;
  // The label a searched value was picked under, kept only while that value is
  // still the one applied. A saved view, Clear filters, or the reader deleting
  // the row can also change the filter. A label held past that would name the
  // wrong record.
  const [picked, setPicked] = useState<Record<string, [string, string]>>({});
  const labelFor = (key: string, value: string) => {
    const remembered = picked[key];
    return remembered && remembered[0] === value ? remembered[1] : undefined;
  };
  const applyFilter = (key: string, value: string, label: string) => {
    setPicked((prev) => ({ ...prev, [key]: [value, label] }));
    change(key, value);
  };
  const deleteFilter = (key: string) => change(key, "");
  const root = useRef<HTMLDivElement>(null);
  // A closing menu takes focus with it. So a chip's pick or delete hands focus
  // on: to the first of `rows` that is drawn, else to View.
  const focusApplied = (...rows: number[]) => {
    const targets = root.current?.querySelectorAll<HTMLElement>(
      ".lt-applied :is(.lt-frow-value, .lt-frow-flag .lt-frow-more)",
    );
    const row = rows.map((index) => targets?.[index]).find(Boolean);
    (row ?? root.current?.querySelector<HTMLElement>(".lt-vtrigger"))?.focus();
  };

  const rows: ViewRow[] = [
    ...viewRows,
    // A list with a Filters drawer keeps no Filters row in View.
    ...filtersRow(filterDrawer ? [] : chips, applied, t, (back) => (
      <FilterStep
        chips={chips}
        chosen={chosen}
        labelFor={labelFor}
        onPick={applyFilter}
        onDelete={deleteFilter}
        back={back}
      />
    )),
    ...sortRows(sort, sortOptions, t),
    ...displayRows,
  ];
  // Which rows exist before how they are drawn, as in the rows above.
  const toggles: ViewToggle[] = [
    ...(archived ? [archivedToggle(archived, t)] : []),
    ...displayToggles,
  ];
  const hasPanel =
    rows.length > 0 ||
    toggles.length > 0 ||
    panelLayout !== undefined ||
    saveView !== undefined;

  const appliedRows = drawn.length > 0 && (
    <AppliedFilters>
      {(menuHost) =>
        drawn.map((chip, index) => (
          <FilterRow
            key={chip.key}
            chip={chip}
            value={held[chip.key] ?? ""}
            pickedLabel={labelFor(chip.key, held[chip.key] ?? "")}
            openSegment={openRowSegment(openMenu, chip.key)}
            onToggleSegment={(next) => {
              const key = `row:${chip.key}:${next}`;
              setOpenMenu(openMenu === key ? null : key);
            }}
            onPick={(value, label) => {
              applyFilter(chip.key, value, label);
              setOpenMenu(null);
              // The any option takes the filter, and this row, away.
              focusApplied(...(value ? [index] : [index + 1, index - 1]));
            }}
            onDelete={() => {
              if (chip.key === ARCHIVED_ROW) {
                archived?.onChange(false);
              } else {
                deleteFilter(chip.key);
              }
              setOpenMenu(null);
              focusApplied(index + 1, index - 1);
            }}
            menuHost={menuHost}
          />
        ))
      }
    </AppliedFilters>
  );

  return (
    <div className={toolsClass(filterDrawer)} ref={root}>
      {bulk || (
        <>
          {/* What the list is OF comes before what narrows it: a pipeline is
              the board itself, not a filter on it. */}
          {lead}
          {search && (
            <ListSearch
              search={search}
              chips={chips}
              chosen={chosen}
              onPick={onChipChange ? applyFilter : undefined}
              onFocus={() => setOpenMenu(null)}
              menuOpen={openMenu !== null}
            />
          )}
          {filterDrawer && (
            <FilterDials
              chips={every}
              chosen={held}
              pinned={pinned}
              quick={quick}
              labelFor={labelFor}
              onPick={applyFilter}
              onDelete={deleteFilter}
              search={search}
              moreRows={allRows.length - drawn.length}
              openMenu={openMenu}
              setOpenMenu={setOpenMenu}
            >
              {appliedRows}
            </FilterDials>
          )}
          {panelLayout === undefined && layout && (
            <div className="lt-layout">{layout}</div>
          )}
          {hasPanel && (
            <ListViewMenu
              open={openMenu === VIEW_MENU}
              onOpenChange={(next) => setOpenMenu(next ? VIEW_MENU : null)}
              filterCount={filterDrawer ? 0 : applied.length}
              changed={changed}
              layout={panelLayout}
              rows={rows}
              toggles={toggles}
              footer={saveView}
            />
          )}
          {tools}
        </>
      )}
      <div className="lt-notice">{notice}</div>
      {!filterDrawer && <UnderRow quick={quick}>{appliedRows}</UnderRow>}
    </div>
  );
}

// Under the search's row: the quick filters, then the applied rows.
function UnderRow({
  quick,
  children,
}: Readonly<{ quick: readonly QuickFilter[]; children: ReactNode }>) {
  const t = useT();
  return (
    <>
      {quick.length > 0 && (
        <div className="lt-quick">
          <QuickFilters filters={quick} label={t("list.quickFilters")} />
        </div>
      )}
      {children}
    </>
  );
}

// The list's filters with the screen's own beside them, and the one writer
// that sends each key to whichever of the two holds it.
function withOwnFilters(
  chips: readonly ListChip[],
  chosen: Readonly<Record<string, string>>,
  onChipChange: ((key: string, value: string) => void) | undefined,
  own: OwnFilters | undefined,
) {
  const change = (key: string, value: string) =>
    own?.chips.some((chip) => chip.key === key)
      ? own.onChange(key, value)
      : onChipChange?.(key, value);
  // The drawer heads a group where its first chip is, so these go in whole.
  const lastOfGroup = chips.findLastIndex((chip) => chip.group === own?.after);
  const at = lastOfGroup < 0 ? chips.length : lastOfGroup + 1;
  return own
    ? {
        every: [...chips.slice(0, at), ...own.chips, ...chips.slice(at)],
        held: { ...chosen, ...own.chosen },
        change,
      }
    : { every: chips, held: chosen, change };
}

// The applied rows: each filter the head does not already state, and Show
// archived while it is on. Archived records widen the list as a filter narrows
// it, so the switch is said where the filters are, and taken off the same way.
function drawnRows(
  applied: readonly ListChip[],
  chosen: Readonly<Record<string, string>>,
  stated: Readonly<Record<string, string>>,
  archived: Archived | undefined,
  t: Translator,
): ListChip[] {
  const unstated = applied.filter(
    (chip) => !chipStated(chip, chosen[chip.key] ?? "", stated),
  );
  if (!archived?.checked) {
    return unstated;
  }
  return [
    ...unstated,
    {
      key: ARCHIVED_ROW,
      label: t("list.archivedShown"),
      allLabel: "",
      options: [],
      flag: true,
    },
  ];
}

function filtersRow(
  chips: readonly ListChip[],
  applied: readonly ListChip[],
  t: Translator,
  step: ViewRow["step"],
): ViewRow[] {
  if (chips.length === 0) {
    return [];
  }
  const row: ViewRow = {
    key: "filters",
    label: t("table.filters"),
    value:
      applied.length > 0
        ? applied.map((chip) => chip.label).join(", ")
        : t("list.viewMenuNone"),
    changed: applied.length > 0,
    ownHead: true,
    step,
  };
  return [row];
}

function sortRows(
  sort: SortControl | undefined,
  options: readonly SortOption[],
  t: Translator,
): ViewRow[] {
  if (!sort || options.length === 0) {
    return [];
  }
  return [
    {
      key: "sort",
      label: t("table.sort"),
      value: sortSummary(sort, options, t),
      // "Default order" is the server's own, so it carries no dot.
      changed: sort.value !== "" && sort.value !== (sort.initial ?? ""),
      step: () => <SortStep sort={sort} options={options} />,
    },
  ];
}

// Below the fold the line scrolls sideways and would clip a menu opened inside
// it, so each row's menus are drawn under the line instead.
function AppliedFilters({
  children,
}: Readonly<{ children: (menuHost: HTMLElement | null) => ReactNode }>) {
  const folded = useFoldedViewport();
  const [host, setHost] = useState<HTMLDivElement | null>(null);
  return (
    <div className="lt-applied">
      <div className="lt-applied-rows">{children(folded ? host : null)}</div>
      <div className="lt-applied-menus" ref={setHost} />
    </div>
  );
}

type Archived = { checked: boolean; onChange: (next: boolean) => void };

function archivedToggle(archived: Archived, t: Translator): ViewToggle {
  return { key: "archived", label: t("list.showArchived"), ...archived };
}

/** Show archived for a list with no View panel, as the panel draws it. */
export function ArchivedSwitch({ archived }: Readonly<{ archived: Archived }>) {
  const t = useT();
  return <ToggleRow toggle={archivedToggle(archived, t)} alone />;
}
