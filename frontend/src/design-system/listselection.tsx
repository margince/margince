// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type ReactNode,
  type RefObject,
  useEffect,
  useEffectEvent,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { formatNumber } from "../format/format";
import { useLocale, usePlural, useT } from "../i18n";
import { Button, Checkbox } from "./atoms";
import { coveredByDialog, panelsOpenedFrom } from "./dialogfocus";
import { useFocusHandoff } from "./focushandoff";
import { IconAction } from "./iconaction";
import type { ListSelection } from "./listcolumn";
import { SelectionBar } from "./selectionbar";
import { useDetailTooltip } from "./tooltip";

const NOTHING: ReadonlySet<string> = new Set();

/**
 * A list's row selection, by key. Only rows the list holds now count as
 * selected. A row that left the result set cannot linger unseen. A tick past
 * `limit` adds nothing.
 */
export function useRowSelection<Row>({
  rows,
  keyOf,
  limit = Number.POSITIVE_INFINITY,
}: Readonly<{
  rows: readonly Row[];
  keyOf: (row: Row) => string;
  limit?: number;
}>) {
  const [picked, setPicked] = useState<ReadonlySet<string>>(NOTHING);
  const heldKeys = new Set(rows.map(keyOf));
  // A key the list no longer holds is dropped, so returning to an earlier
  // filter does not bring an old selection back.
  if ([...picked].some((key) => !heldKeys.has(key))) {
    setPicked(new Set([...picked].filter((key) => heldKeys.has(key))));
  }
  const selectedRows = rows.filter((row) => picked.has(keyOf(row)));
  const selected: ReadonlySet<string> = new Set(selectedRows.map(keyOf));
  return {
    selected,
    selectedRows,
    limit,
    onChange: (changed: readonly Row[], on: boolean) =>
      setPicked((prev) => {
        const next = new Set(prev);
        for (const row of changed) {
          const key = keyOf(row);
          if (!on) {
            next.delete(key);
          } else if (next.size < limit) {
            next.add(key);
          }
        }
        return next;
      }),
    /** Keep only these keys selected, e.g. the rows a bulk run refused. */
    replace: (keys: Iterable<string>) => setPicked(new Set(keys)),
    clear: () => setPicked(NOTHING),
  };
}

/**
 * How far a walk has read, of the rows it will end with: the server's count,
 * or the limit when that is lower. Without a count the end is not known, and
 * the limit alone would name a target a short list never reaches. A count the
 * walk has already passed is stale, so it names no end either.
 */
function walkProgress(
  walking: boolean,
  held: number,
  limit: number,
  total: number | undefined,
) {
  if (!walking) {
    return undefined;
  }
  const of =
    total === undefined || held > total ? undefined : Math.min(limit, total);
  return { held: Math.min(held, of ?? limit), of };
}

/**
 * What the table offers over a selection: the header box for the page, and
 * "Select all" for every matching row, up to the limit.
 *
 * "Select all" asks for the next pages one at a time, then ticks the rows. It
 * stops once it holds every row or enough to fill the limit. Each answer grows
 * `rows`, and only that growth asks for the next page. No read is asked twice.
 * While it reads, `progress` says how many rows it holds of how many it wants.
 */
export function useSelectAll<Row>({
  rows,
  pageRows,
  rowKey,
  selection,
  hasMore,
  onLoadMore,
  failed,
  total,
}: Readonly<{
  rows: readonly Row[];
  pageRows: readonly Row[];
  rowKey: (row: Row) => string;
  selection?: ListSelection<Row>;
  hasMore: boolean;
  onLoadMore?: () => void;
  failed: boolean;
  /** How many rows match on the server, when it counts them. */
  total?: number;
}>) {
  // The row count when Select all was pressed; null while not walking.
  const [walkFrom, setWalkFrom] = useState<number | null>(null);
  const walking = walkFrom !== null;
  // The row count when the walk last asked for a page.
  const askedAt = useRef(-1);
  const isSelectable = (row: Row) => selection?.selectable?.(row) !== false;
  const isSelected = (row: Row) =>
    selection?.selected.has(rowKey(row)) ?? false;
  const held = rows.filter(isSelectable);
  const onPage = pageRows.filter(isSelectable);
  const limit = selection?.limit ?? Number.POSITIVE_INFINITY;
  const count = selection?.selected.size ?? 0;
  const canLoad = hasMore && onLoadMore !== undefined;
  // Distinct keys: a row read twice across pages must not end the walk early.
  const heldCount = new Set(held.map(rowKey)).size;
  const holdsEnough = !canLoad || heldCount >= limit;
  const complete = !canLoad && held.every(isSelected);
  const atLimit = count >= limit;
  // The walk ends once its ticks have landed or a read failed. Fewer rows than
  // at the press means the list was narrowed, which ends it too.
  const narrowed = walkFrom !== null && rows.length < walkFrom;
  if (walking && (failed || complete || atLimit || narrowed)) {
    setWalkFrom(null);
  }

  // Not a passive effect: a clear before it ran would get its ticks back.
  useLayoutEffect(() => {
    if (!walking || failed || narrowed || !selection) {
      return;
    }
    if (holdsEnough) {
      selection.onChange(held, true);
    } else if (rows.length !== askedAt.current) {
      askedAt.current = rows.length;
      onLoadMore?.();
    }
  }, [
    walking,
    failed,
    narrowed,
    holdsEnough,
    rows.length,
    selection,
    held,
    onLoadMore,
  ]);

  const pageOn = onPage.length > 0 && onPage.every(isSelected);
  return {
    page: {
      shown: selection !== undefined && onPage.length > 0,
      checked: pageOn,
      mixed: !pageOn && onPage.some(isSelected),
      toggle: () => {
        if (pageOn) setWalkFrom(null);
        selection?.onChange(onPage, !pageOn);
      },
    },
    complete,
    atLimit,
    // Rows match that the limit leaves out of the selection.
    capped: atLimit && (canLoad || held.length > count),
    pending: walking,
    // The server counts every matching row. A list that leaves some out of the
    // selection has no known end, so its walk shows the count alone.
    progress: walkProgress(
      walking,
      heldCount,
      limit,
      selection?.selectable === undefined ? total : undefined,
    ),
    run: () => {
      askedAt.current = -1;
      setWalkFrom(rows.length);
    },
    /** Ends the walk too, so a page that lands later ticks nothing. A page
     * read at an offset is in view without being in `rows`. */
    clear: () => {
      setWalkFrom(null);
      selection?.onChange([...held, ...onPage], false);
    },
    limit,
  };
}

export type RowSelection<Row> = ReturnType<typeof useRowSelection<Row>>;

export type SelectAll = ReturnType<typeof useSelectAll>;

/** The header box: ticks or unticks every row on the rendered page. */
export function PageSelectBox({ all }: Readonly<{ all: SelectAll }>) {
  const t = useT();
  if (!all.page.shown) {
    return null;
  }
  return (
    <Checkbox
      className="lt-select"
      label={t("bulk.selectPage")}
      labelHidden
      checked={all.page.checked}
      indeterminate={all.page.mixed}
      onChange={all.page.toggle}
    />
  );
}

/**
 * The box's place where no box is drawn, at its size and gap, so the name
 * beside it starts where a ticked row's does.
 */
export function SelectSlot({
  loading = false,
  reason,
  reasonId,
}: Readonly<{
  /** The rows are loading: the place pulses with the bones beside it. */
  loading?: boolean;
  /** Why the verbs refuse this row: the place's tip, and the text `reasonId` names. */
  reason?: string;
  reasonId?: string;
}>) {
  const { ref, trigger, tip } = useDetailTooltip<HTMLSpanElement>(
    reason ?? "",
    false,
  );
  const className = `lt-select lt-select-slot${loading ? " skeleton" : ""}`;
  if (!reason) {
    return <span className={className} aria-hidden="true" />;
  }
  // The place takes no focus, so the row is what the reason describes.
  return (
    <span ref={ref} className={className} {...trigger}>
      {tip}
      <span id={reasonId} hidden>
        {reason}
      </span>
    </span>
  );
}

/**
 * "Select all", at the end of the bulk bar. It goes once every matching row is
 * selected, or the limit is reached.
 */
export function SelectAllControls({
  all,
}: Readonly<{ all: SelectAll }>): ReactNode {
  const plural = usePlural();
  const { locale } = useLocale();
  return (
    <span className="lt-bulkall">
      {all.capped && (
        <span className="t-caption">
          {plural("bulk.selectionLimit", all.limit, {
            count: formatNumber(all.limit, locale),
          })}
        </span>
      )}
      {all.progress && (
        <span className="t-caption">
          {all.progress.of === undefined
            ? plural("bulk.selecting", all.progress.held, {
                count: formatNumber(all.progress.held, locale),
              })
            : plural("bulk.selectingOf", all.progress.held, {
                count: formatNumber(all.progress.held, locale),
                total: formatNumber(all.progress.of, locale),
              })}
        </span>
      )}
      {!all.complete && !all.atLimit && <SelectAllButton all={all} />}
    </span>
  );
}

function SelectAllButton({ all }: Readonly<{ all: SelectAll }>) {
  const t = useT();
  const button = useRef<HTMLButtonElement>(null);
  useFocusHandoff(button, barInFocus, { preventScroll: true });
  return (
    <Button
      ref={button}
      variant="ghost"
      pending={all.pending}
      onClick={all.run}
    >
      {t("bulk.selectAll")}
    </Button>
  );
}

// Not the bar's first control: a held Enter would press it.
function barInFocus(): HTMLElement | null {
  return document.activeElement?.closest<HTMLElement>(".lt-bulkbar") ?? null;
}

/**
 * The bulk bar, in the toolbar's row while anything is selected. ✕ or Escape
 * clears the selection and gives the row back to the search.
 */
export function ListBulkBar<Row>({
  selection,
  all,
}: Readonly<{ selection: ListSelection<Row>; all: SelectAll }>) {
  const t = useT();
  const bar = useRef<HTMLDivElement>(null);
  useClearOnEscape(
    bar,
    all.clear,
    ".lt",
    ':is(.lt-head, .lt-tools) [aria-expanded="true"]',
  );
  return (
    <SelectionBar inToolbar barRef={bar}>
      <IconAction
        action="dismiss"
        label={t("bulk.clearSelection")}
        onClick={all.clear}
      />
      {selection.bar}
      <SelectAllControls all={all} />
    </SelectionBar>
  );
}

/** Escape clears while focus is in `within` or nowhere, and a drawer stays open.
 * An `openControl` match, a panel from `within` or a dialog over it goes first. */
export function useClearOnEscape(
  bar: RefObject<HTMLElement | null>,
  clear: () => void,
  within: string,
  openControl?: string,
) {
  const latest = useEffectEvent(clear);
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      const region = bar.current?.closest<HTMLElement>(within);
      if (
        event.key !== "Escape" ||
        event.defaultPrevented ||
        !region ||
        !focusIsIn(region) ||
        (openControl !== undefined && region.querySelector(openControl)) ||
        panelsOpenedFrom(region).length > 0 ||
        coveredByDialog(region)
      ) {
        return;
      }
      event.preventDefault();
      latest();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [bar, within, openControl]);
}

function focusIsIn(region: Element): boolean {
  const active = document.activeElement;
  return active === null || active === document.body || region.contains(active);
}

export function holdsTicks<Row>(
  selection: ListSelection<Row> | undefined,
): selection is ListSelection<Row> {
  return selection !== undefined && selection.selected.size > 0;
}
