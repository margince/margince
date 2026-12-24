// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type KeyboardEvent as ReactKeyboardEvent,
  type ReactNode,
  useId,
} from "react";
import { formatNumber } from "../format/format";
import { useLocale, usePlural } from "../i18n";
import { isImeCommit } from "../lib/imecommit";
import { useActiveOptionVisible } from "./anchoredpopup";
import { comboboxAria } from "./listoption";
import type { Walkable } from "./selectlistbox";
import { type ListKey, useActiveRow, walkedTo } from "./suggestlist";

// A modified press is the text box's own: Shift+Home selects what was typed.
function listKeyOf(event: ReactKeyboardEvent): ListKey | null {
  if (event.shiftKey || event.ctrlKey || event.metaKey || event.altKey) {
    return null;
  }
  switch (event.key) {
    case "ArrowDown":
    case "ArrowUp":
    case "Home":
    case "End":
      return event.key;
    default:
      return null;
  }
}

/**
 * The active row, keys and ARIA of a search box over a listbox drawn under it.
 * With `open` false the rows are held back, and an arrow calls `onOpen`.
 * Escape is the caller's: only it knows which layer the key should close.
 */
export function useInlineListbox<T extends Walkable>({
  rows,
  open = true,
  onOpen,
  onPick,
}: Readonly<{
  rows: readonly T[];
  open?: boolean;
  onOpen?: () => void;
  onPick: (row: T) => void;
}>) {
  const listboxId = useId();
  const listed = open && rows.length > 0;
  const [active, setActive] = useActiveRow(listed ? rows.length : 0);
  useActiveOptionVisible(listed, active, listboxId);
  const optionDomId = (index: number) => `${listboxId}-option-${index}`;

  const onKeyDown = (event: ReactKeyboardEvent) => {
    if (isImeCommit(event)) {
      return;
    }
    const key = listKeyOf(event);
    if (key !== null) {
      // With no row to walk, Home and End still move the caret.
      if (!listed && (key === "Home" || key === "End")) {
        return;
      }
      event.preventDefault();
      onOpen?.();
      setActive((current) => walkedTo(current, key, rows));
      return;
    }
    const row = rows[active];
    if (event.key === "Enter" && row) {
      event.preventDefault();
      onPick(row);
    }
  };

  return {
    listed,
    listboxId,
    active,
    setActive,
    optionDomId,
    onKeyDown,
    fieldAria: comboboxAria(
      listboxId,
      listed,
      active === -1 ? undefined : optionDomId(active),
    ),
  };
}

/**
 * `status` in words on screen, or the row count for a screen reader alone.
 * Always mounted: a live region announces a change to its text, not its arrival.
 */
export function ResultStatus({
  status,
  count,
  className,
}: Readonly<{ status: ReactNode; count: number; className?: string }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  return (
    <p className={status === null ? "sr-only" : className} aria-live="polite">
      {status ??
        (count > 0 &&
          plural("picker.results", count, {
            count: formatNumber(count, locale),
          }))}
    </p>
  );
}
