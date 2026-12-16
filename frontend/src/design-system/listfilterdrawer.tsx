// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId } from "react";
import { useT } from "../i18n";
import { Button } from "./button";
import { DrawerBody, DrawerFoot, DrawerHead } from "./drawerbands";
import { type QuickFilter, QuickFilters } from "./filterpills";
import { Heading } from "./heading";
import { FilterStep } from "./listfilter";
import type { ListChip } from "./listsurface.dials";
import { Modal } from "./modal";

/**
 * Every filter a list offers, in a drawer at the page's edge: the Filters
 * step of the View panel, given the room to list each group at once. A pick
 * applies at once, so the list behind the drawer is the count of what it holds.
 */
export function FilterDrawer({
  open,
  onClose,
  chips,
  chosen,
  quick = [],
  labelFor,
  onPick,
  onDelete,
  onClearAll,
}: Readonly<{
  open: boolean;
  onClose: () => void;
  chips: readonly ListChip[];
  chosen: Readonly<Record<string, string>>;
  /** The list's shortcuts (Closing this month), pressed above the groups. */
  quick?: readonly QuickFilter[];
  labelFor: (key: string, value: string) => string | undefined;
  onPick: (key: string, value: string, label: string) => void;
  onDelete: (key: string) => void;
  /** Clears every filter; absent while none is applied. */
  onClearAll?: () => void;
}>) {
  const t = useT();
  const titleId = useId();
  return (
    <Modal open={open} onClose={onClose} labelledBy={titleId} intent="drawer">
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
          chips={chips}
          chosen={chosen}
          labelFor={labelFor}
          onPick={onPick}
          onDelete={onDelete}
        />
      </DrawerBody>
      <DrawerFoot>
        {onClearAll && (
          <Button variant="ghost" onClick={onClearAll}>
            {t("table.clearFilters")}
          </Button>
        )}
        <Button variant="primary" onClick={onClose}>
          {t("table.filtersDone")}
        </Button>
      </DrawerFoot>
    </Modal>
  );
}
