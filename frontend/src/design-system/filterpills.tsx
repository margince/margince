// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A row of pills that narrows a list to one of its parts.
//
// Not a SegmentedControl. That control offers a setting — two or three equal
// alternatives, drawn as one joined object because exactly one of them is on.
// These are cuts THROUGH a list: each says how much of the list it holds, the
// first one holds all of it, and a reader picks one to look at rather than to
// set. Joined into a single object the counts read as part of one label, and
// the row stopped saying what it is for.

import { useRef } from "react";
import { floorFigure } from "../format/figure";
import { formatNumber } from "../format/format";
import { useLocale, useT } from "../i18n";
import { Check } from "./icons";
import { clippedClass, useClippedEdges } from "./scrollregion";
import "./filterpills.css";

export type FilterPill<Value extends string> = {
  value: Value;
  label: string;
  // How much this cut holds. Absent draws no number — which is NOT a zero: a
  // list still loading knows nothing yet.
  count?: number;
  // The count is a floor, drawn "25+". Without the mark a floor reads as a
  // total, which is a wrong number rather than a bounded one.
  floor?: boolean;
  // A small mark before the label that carries the cut's colour, so a bar
  // drawn in the same colours can be read through the pills. The caller's
  // stylesheet paints it by this value; absent draws no mark.
  mark?: string;
};

/**
 * FilterPills is the row, with the current cut marked.
 *
 * The count rides inside the button so it joins the accessible name — a screen
 * reader announces "Conversations 5" rather than leaving the figure to a
 * sighted reader alone.
 */
export function FilterPills<Value extends string>({
  pills,
  value,
  onChange,
  label,
  layout = "row",
  disabled,
}: Readonly<{
  pills: readonly FilterPill<Value>[];
  value: Value;
  onChange: (next: Value) => void;
  // What this row cuts, for a reader who meets the buttons without the list.
  label?: string;
  /**
   * `row` is the strip across the top of a list. `list` stacks the cuts as
   * a column of full-width rows with the count at the far end — the shape a
   * lanes column beside a queue takes, where the reader runs down the cuts
   * the way they run down the rows.
   */
  layout?: "row" | "list";
  /** Holds the whole row while the work it chose is still running. */
  disabled?: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  return (
    <fieldset
      className={
        layout === "list" ? "filterpills filterpills-list" : "filterpills"
      }
      aria-label={label ?? t("filter.label")}
      disabled={disabled}
    >
      {pills.map((pill) => (
        <button
          key={pill.value}
          type="button"
          className="filterpill"
          aria-pressed={pill.value === value}
          onClick={() => onChange(pill.value)}
        >
          {pill.mark && (
            <i
              className="filterpill-mark"
              data-mark={pill.mark}
              aria-hidden="true"
            />
          )}
          {pill.label}
          {pill.count !== undefined && (
            <span className="t-num">
              {floorFigure(
                formatNumber(pill.count, locale),
                pill.floor ?? false,
                pill.count,
              )}
            </span>
          )}
        </button>
      ))}
    </fieldset>
  );
}

/** One narrowing a reader turns on or off with a press. */
export type QuickFilter = Readonly<{
  id: string;
  label: string;
  pressed: boolean;
  onToggle: () => void;
}>;

/**
 * A row of shortcuts into a list's own filters, any number pressed at once.
 * Each pill is pressed while the filters it stands for apply, so a pill and the
 * applied filter below it can never disagree.
 */
export function QuickFilters({
  filters,
  label,
}: Readonly<{ filters: readonly QuickFilter[]; label: string }>) {
  const strip = useRef<HTMLFieldSetElement>(null);
  const edges = useClippedEdges(strip);
  return (
    <fieldset
      ref={strip}
      className={clippedClass("filterpills", edges)}
      aria-label={label}
    >
      {filters.map((filter) => (
        <button
          key={filter.id}
          type="button"
          className="filterpill filterpill-quick"
          aria-pressed={filter.pressed}
          onClick={filter.onToggle}
        >
          {filter.pressed && <Check aria-hidden="true" strokeWidth={2} />}
          {filter.label}
        </button>
      ))}
    </fieldset>
  );
}
