// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type KeyboardEvent, useRef, useState } from "react";
import { pressedLetter } from "../lib/chord";
import { characterKeyRefused } from "../lib/keyguard";
import { binding, type ShortcutId } from "../lib/keymap";
import { singleKeyShortcutsOn, useShortcutHandler } from "../lib/shortcuts";

type RowCommand = "down" | "up" | "open" | "select";

function keyOf(id: ShortcutId): string {
  const keys = binding(id).keys;
  return keys.kind === "sequence" ? keys.keys[0] : keys.key;
}

const NAMED_COMMANDS: ReadonlyMap<string, RowCommand> = new Map([
  [keyOf("list.downArrow"), "down"],
  [keyOf("list.upArrow"), "up"],
  [keyOf("list.open"), "open"],
]);

const LETTER_COMMANDS: ReadonlyMap<string, RowCommand> = new Map([
  [keyOf("list.down"), "down"],
  [keyOf("list.up"), "up"],
  [keyOf("list.select"), "select"],
]);

function rowCommand(event: globalThis.KeyboardEvent): RowCommand | undefined {
  if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) {
    return undefined;
  }
  const named = NAMED_COMMANDS.get(event.key);
  if (named !== undefined) {
    return named;
  }
  if (!singleKeyShortcutsOn() || characterKeyRefused(event)) {
    return undefined;
  }
  const letter = pressedLetter(event);
  return letter === null ? undefined : LETTER_COMMANDS.get(letter);
}

/** Focus the next row that takes focus; a detail row between two takes none. */
function stepRow(from: Element, step: 1 | -1): void {
  let next = step === 1 ? from.nextElementSibling : from.previousElementSibling;
  while (next !== null && !next.hasAttribute("tabindex")) {
    next = step === 1 ? next.nextElementSibling : next.previousElementSibling;
  }
  if (next instanceof HTMLElement) {
    next.focus();
  }
}

export type RowFocusProps = Readonly<{
  tabIndex: 0 | -1;
  ref: ((node: HTMLTableRowElement | null) => void) | undefined;
  onFocus: () => void;
  onKeyDown: (event: KeyboardEvent<HTMLTableRowElement>) => void;
}>;

/**
 * Roving focus over a table's rows. One row is in the tab order. The arrows,
 * J and K move between rows; Enter opens one and X selects it.
 *
 * The table keeps its `table` role, and the row takes focus as a whole. A
 * `grid` would promise a cell-by-cell walk that these rows do not offer.
 */
export function useRowFocus<Row>({
  rows,
  rowKey,
  onOpen,
  onSelect,
  fromPage = false,
}: Readonly<{
  rows: readonly Row[];
  rowKey: (row: Row) => string;
  onOpen?: (row: Row) => void;
  onSelect?: (row: Row) => void;
  /** J and K bring focus into the rows from anywhere on the page. */
  fromPage?: boolean;
}>): (row: Row) => RowFocusProps {
  const [held, setHeld] = useState<string>();
  const roving = useRef<HTMLTableRowElement | null>(null);
  const keys = rows.map(rowKey);
  const current = held !== undefined && keys.includes(held) ? held : keys[0];
  const enter = () => roving.current?.focus();
  const reachable = fromPage && keys.length > 0;
  useShortcutHandler("list.down", enter, reachable);
  useShortcutHandler("list.up", enter, reachable);

  // An arrow is spent at either end too, so it never scrolls the page instead.
  const run = (command: RowCommand, row: Row, from: Element): boolean => {
    if (command === "down" || command === "up") {
      stepRow(from, command === "down" ? 1 : -1);
      return true;
    }
    const act = command === "open" ? onOpen : onSelect;
    act?.(row);
    return act !== undefined;
  };

  return (row) => {
    const key = rowKey(row);
    return {
      tabIndex: key === current ? 0 : -1,
      ref:
        key === current
          ? (node) => {
              roving.current = node;
            }
          : undefined,
      onFocus: () => setHeld(key),
      onKeyDown: (event) => {
        // A control inside the row answers its own keys.
        if (event.target !== event.currentTarget) {
          return;
        }
        const command = rowCommand(event.nativeEvent);
        if (command && run(command, row, event.currentTarget)) {
          event.preventDefault();
        }
      },
    };
  };
}
