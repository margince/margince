import { type ReactNode, useRef, useState } from "react";
import { type Translator, useT } from "../i18n";
import { useFoldedViewport, useViewportUnder } from "../lib/viewport";
import { type QuickFilter, QuickFilters } from "./filterpills";
import { FilterRow, FilterStep } from "./listfilter";
import { ListSearch, type ListSearchControl } from "./listsearch";
import { SortStep, sortSummary } from "./listsort";
import {
  chipStated,
  type ListChip,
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
  openMenu: string | null;
  setOpenMenu: (next: string | null) => void;
}>) {
  const t = useT();
  // From 768px up the switch has room beside the search. There a reader sees
  // which of the two they are on; under it, it waits in View.
  const layoutInRow = !useViewportUnder(LAYOUT_IN_PANEL_MAX_WIDTH);
  const applied = chips.filter((chip) => chosen[chip.key]);
  const drawn = drawnRows(applied, chosen, stated, archived, t);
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
    onChipChange?.(key, value);
  };
  const deleteFilter = (key: string) => onChipChange?.(key, "");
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
    ...(chips.length > 0
      ? [
          filtersRow(applied, t, (back) => (
            <FilterStep
              chips={chips}
              chosen={chosen}
              labelFor={labelFor}
              onPick={applyFilter}
              onDelete={deleteFilter}
              back={back}
            />
          )),
        ]
      : []),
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

  return (
    <div className="lt-tools" ref={root}>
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
          {panelLayout === undefined && layout && (
            <div className="lt-layout">{layout}</div>
          )}
          {hasPanel && (
            <ListViewMenu
              open={openMenu === VIEW_MENU}
              onOpenChange={(next) => setOpenMenu(next ? VIEW_MENU : null)}
              filterCount={applied.length}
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
      {quick.length > 0 && (
        <div className="lt-quick">
          <QuickFilters filters={quick} label={t("list.quickFilters")} />
        </div>
      )}
      {drawn.length > 0 && (
        <AppliedFilters>
          {(menuHost) =>
            drawn.map((chip, index) => (
              <FilterRow
                key={chip.key}
                chip={chip}
                value={chosen[chip.key] ?? ""}
                pickedLabel={labelFor(chip.key, chosen[chip.key] ?? "")}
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
      )}
    </div>
  );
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
  applied: readonly ListChip[],
  t: Translator,
  step: ViewRow["step"],
): ViewRow {
  return {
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
