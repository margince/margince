// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { QuickFilter } from "../design-system/filterpills";
import type { ListChip } from "../design-system/listtable";
import type { useT } from "../i18n";
import { withoutStrandedTagMode } from "../lib/tagfilter";
import type { QuickFilterSpec } from "./listquery";
import { pickedFilters } from "./listqueryviews";

type Filters = Readonly<Record<string, string>>;

/**
 * Whether the list offers a chip for every filter a quick filter sets. Then a
 * filter it puts on always has a row to show it and a way to clear it.
 */
export function quickFilterOffered(
  chips: readonly ListChip[],
  wanted: Readonly<Record<string, string>>,
): boolean {
  return Object.keys(wanted).every((key) =>
    chips.some(
      (chip) =>
        chip.key === key ||
        chip.options.some((option) => option.value.startsWith(`${key}:`)),
    ),
  );
}

/** Whether every filter a quick filter stands for applies now. */
export function quickFilterPressed(
  wanted: Readonly<Record<string, string>>,
  filters: Readonly<Record<string, string>>,
): boolean {
  return Object.entries(wanted).every(([key, value]) => filters[key] === value);
}

/**
 * The filters after a press on a quick filter. Off, each of its filters goes
 * on as a pick on its chip would, so a dial it cannot share the list with
 * gives way. On, its filters come off and every other one stays.
 */
export function toggledQuickFilter(
  chips: readonly ListChip[],
  current: Readonly<Record<string, string>>,
  wanted: Readonly<Record<string, string>>,
): Record<string, string> {
  if (quickFilterPressed(wanted, current)) {
    const filters = { ...current };
    for (const key of Object.keys(wanted)) {
      delete filters[key];
    }
    return withoutStrandedTagMode(filters);
  }
  return Object.entries(wanted).reduce((filters, [key, value]) => {
    const composite = `${key}:${value}`;
    const owner = chips.find((chip) =>
      chip.options.some((option) => option.value === composite),
    );
    return owner
      ? pickedFilters(chips, filters, owner.key, composite)
      : pickedFilters(chips, filters, key, value);
  }, current);
}

/**
 * The filters the list's head already says: the lit tab's and each pressed
 * quick filter's. An applied row that only repeats one of them is not drawn,
 * and the View panel still lists it.
 */
export function statedByHead(
  litTab: Readonly<Record<string, string>> | undefined,
  pressed: readonly Readonly<Record<string, string>>[],
): Readonly<Record<string, string>> {
  return Object.assign({}, litTab, ...pressed);
}

/**
 * The quick filters a list draws, and what its head states with them. `onFilters`
 * takes the filters a press leaves, from the filters it was pressed on.
 */
export function quickFilterRow(
  specs: readonly QuickFilterSpec[],
  chips: readonly ListChip[],
  filters: Filters,
  litTab: Filters | undefined,
  t: ReturnType<typeof useT>,
  onFilters: (next: (prev: Filters) => Record<string, string>) => void,
): { quick: QuickFilter[]; stated: Filters } {
  const offered = specs.filter((spec) =>
    quickFilterOffered(chips, spec.filters),
  );
  const pressed = offered.filter((spec) =>
    quickFilterPressed(spec.filters, filters),
  );
  return {
    quick: offered.map((spec) => ({
      id: spec.label,
      label: t(spec.label),
      pressed: pressed.includes(spec),
      onToggle: () =>
        onFilters((prev) => toggledQuickFilter(chips, prev, spec.filters)),
    })),
    stated: statedByHead(
      litTab,
      pressed.map((spec) => spec.filters),
    ),
  };
}
