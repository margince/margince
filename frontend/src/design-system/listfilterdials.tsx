// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ListFilter } from "lucide-react";
import { type ReactNode, useId, useRef, useState } from "react";
import { useT } from "../i18n";
import { OptionCount } from "./atoms";
import { Button } from "./button";
import { DrawerBody, DrawerFoot, DrawerHead } from "./drawerbands";
import { type QuickFilter, QuickFilters } from "./filterpills";
import { useFocusHandoff } from "./focushandoff";
import { Heading } from "./heading";
import { FilterStep, PinnedFilter } from "./listfilter";
import type { ListSearchControl } from "./listsearch";
import type { ListChip } from "./listsurface.dials";
import { Modal } from "./modal";

/**
 * The toolbar's filter controls when a list keeps its filters in a drawer.
 * Each pinned filter gets a button, Filters counts what the drawer holds,
 * `children` are the applied rows, and Clear shows while anything narrows.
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
  openMenu: string | null;
  setOpenMenu: (next: string | null) => void;
  children?: ReactNode;
}>) {
  const t = useT();
  const titleId = useId();
  const [drawerOpen, setDrawerOpen] = useState(false);
  const filtersButton = useRef<HTMLButtonElement>(null);
  const applied = chips.filter((chip) => chosen[chip.key]);
  const unpinned = chips.filter((chip) => !pinned.includes(chip.key));
  const count = unpinned.filter((chip) => chosen[chip.key]).length;
  return (
    <>
      {pinned.map((key) => {
        const chip = chips.find((candidate) => candidate.key === key);
        const menu = `pin:${key}`;
        return (
          chip && (
            <PinnedFilter
              key={key}
              chip={chip}
              value={chosen[key] ?? ""}
              pickedLabel={labelFor(key, chosen[key] ?? "")}
              open={openMenu === menu}
              onOpenChange={(next) => setOpenMenu(next ? menu : null)}
              onPick={(picked, label) => onPick(key, picked, label)}
            />
          )
        );
      })}
      <Button
        ref={filtersButton}
        variant="ghost"
        aria-haspopup="dialog"
        onClick={() => {
          setOpenMenu(null);
          setDrawerOpen(true);
        }}
      >
        <ListFilter strokeWidth={1.5} aria-hidden="true" />
        {t("table.filters")}
        {count > 0 && <OptionCount count={count} />}
      </Button>
      {children}
      {(applied.length > 0 || search?.value) && (
        <ClearFilters
          landing={() => filtersButton.current}
          onClear={() => {
            for (const chip of applied) {
              onDelete(chip.key);
            }
            if (search?.value) {
              search.onChange("");
            }
          }}
        />
      )}
      {/* Mounted only while open: a closed drawer costs no render. */}
      {drawerOpen && (
        <Modal
          open
          onClose={() => setDrawerOpen(false)}
          labelledBy={titleId}
          intent="drawer"
        >
          <DrawerHead>
            <Heading size="large" id={titleId} className="t-h2 modal-title">
              {t("table.filters")}
            </Heading>
          </DrawerHead>
          <DrawerBody className="lt-fdrawer">
            {quick.length > 0 && (
              <QuickFilters filters={quick} label={t("list.quickFilters")} />
            )}
            <FilterStep
              chips={unpinned}
              chosen={chosen}
              labelFor={labelFor}
              onPick={onPick}
              onDelete={onDelete}
            />
          </DrawerBody>
          <DrawerFoot>
            <Button variant="primary" onClick={() => setDrawerOpen(false)}>
              {t("table.filtersDone")}
            </Button>
          </DrawerFoot>
        </Modal>
      )}
    </>
  );
}

// Clear leaves once nothing narrows, so focus moves on to Filters with it.
function ClearFilters({
  landing,
  onClear,
}: Readonly<{ landing: () => HTMLElement | null; onClear: () => void }>) {
  const t = useT();
  const self = useRef<HTMLButtonElement>(null);
  useFocusHandoff(self, landing);
  return (
    <Button ref={self} variant="link" onClick={onClear}>
      {t("list.clear")}
    </Button>
  );
}
