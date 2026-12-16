// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ListFilter } from "lucide-react";
import { type ReactNode, useState } from "react";
import { formatNumber } from "../format/format";
import { useLocale, usePlural, useT } from "../i18n";
import { OptionCount } from "./atoms";
import { Button } from "./button";
import type { QuickFilter } from "./filterpills";
import { PinnedFilter } from "./listfilter";
import { FilterDrawer } from "./listfilterdrawer";
import type { ListSearchControl } from "./listsearch";
import type { ListChip } from "./listsurface.dials";

/**
 * The toolbar's filter controls when a list keeps its filters in a drawer:
 * each pinned filter as a button of its own, Filters with the count the drawer
 * holds, the applied rows (`children`), and Clear while anything narrows.
 */
export function FilterDials({
  chips,
  chosen,
  pinned,
  quick,
  labelFor,
  onPick,
  onDelete,
  search,
  moreRows = 0,
  openMenu,
  setOpenMenu,
  children,
}: Readonly<{
  chips: readonly ListChip[];
  chosen: Readonly<Record<string, string>>;
  pinned: readonly string[];
  quick: readonly QuickFilter[];
  labelFor: (key: string, value: string) => string | undefined;
  onPick: (key: string, value: string, label: string) => void;
  onDelete: (key: string) => void;
  /** The toolbar's search, which Clear empties too. */
  search?: ListSearchControl;
  /** Applied rows the toolbar has no room for; a "+N" opens the drawer. */
  moreRows?: number;
  openMenu: string | null;
  setOpenMenu: (next: string | null) => void;
  children?: ReactNode;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const [drawerOpen, setDrawerOpen] = useState(false);
  const applied = chips.filter((chip) => chosen[chip.key]);
  const inDrawer = applied.filter((chip) => !pinned.includes(chip.key));
  const clearFilters = () => {
    for (const chip of applied) {
      onDelete(chip.key);
    }
  };
  const count = inDrawer.length;
  const openDrawer = () => {
    setOpenMenu(null);
    setDrawerOpen(true);
  };
  const typed = Boolean(search?.value);
  return (
    <>
      {pinned.map((key) => {
        const chip = chips.find((candidate) => candidate.key === key);
        if (!chip) {
          return null;
        }
        const value = chosen[key] ?? "";
        const menu = `pin:${key}`;
        return (
          <PinnedFilter
            key={key}
            chip={chip}
            value={value}
            pickedLabel={labelFor(key, value)}
            open={openMenu === menu}
            onOpenChange={(next) => setOpenMenu(next ? menu : null)}
            onPick={(picked, label) => onPick(key, picked, label)}
          />
        );
      })}
      <Button
        variant="ghost"
        className={count > 0 ? "lt-ftrigger on" : "lt-ftrigger"}
        aria-haspopup="dialog"
        onClick={openDrawer}
      >
        <ListFilter strokeWidth={1.5} aria-hidden="true" />
        <span className="lt-vface" aria-hidden="true">
          {t("table.filters")}
          {count > 0 && <OptionCount count={count} />}
        </span>
        <span className="sr-only">
          {count > 0
            ? `${t("table.filters")}, ${plural("list.viewMenuFilters", count, {
                count: formatNumber(count, locale),
              })}`
            : t("table.filters")}
        </span>
      </Button>
      {children}
      {moreRows > 0 && (
        <Button variant="ghost" className="lt-fmore" onClick={openDrawer}>
          <span aria-hidden="true">+{formatNumber(moreRows, locale)}</span>
          <span className="sr-only">
            {plural("list.viewMenuFilters", moreRows, {
              count: formatNumber(moreRows, locale),
            })}
          </span>
        </Button>
      )}
      {(applied.length > 0 || typed) && (
        <Button
          variant="link"
          onClick={() => {
            clearFilters();
            if (typed) {
              search?.onChange("");
            }
          }}
        >
          {t("list.clear")}
        </Button>
      )}
      <FilterDrawer
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        chips={chips.filter((chip) => !pinned.includes(chip.key))}
        chosen={chosen}
        quick={quick}
        labelFor={labelFor}
        onPick={onPick}
        onDelete={onDelete}
        onClearAll={applied.length > 0 ? clearFilters : undefined}
      />
    </>
  );
}
