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

export type RowFocusProps<E extends HTMLElement = HTMLTableRowElement> =
  Readonly<{
    tabIndex: 0 | -1;
    ref: (node: E | null) => void;
    onFocus: () => void;
    onKeyDown: (event: KeyboardEvent<E>) => void;
  }>;

/**
 * Roving focus over a list's `<tr>` or `<li>` rows: one is in the tab order.
 * Arrows, J and K step through `rows` across groups; Enter opens, X selects.
 *
 * A table keeps its `table` role, and the row takes focus as a whole. A
 * `grid` would promise a cell-by-cell walk that these rows do not offer.
 */
export function useRowFocus<Row, E extends HTMLElement = HTMLTableRowElement>({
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
}>): (row: Row) => RowFocusProps<E> {
  const [held, setHeld] = useState<string>();
  const drawn = useRef(new Map<string, E>());
  const keys = rows.map(rowKey);
  const current = held !== undefined && keys.includes(held) ? held : keys[0];
  const enter = () => {
    if (current !== undefined) drawn.current.get(current)?.focus();
  };
  const reachable = fromPage && keys.length > 0;
  useShortcutHandler("list.down", enter, reachable);
  useShortcutHandler("list.up", enter, reachable);

  // Not DOM siblings: rows split over groups have no sibling across the gap.
  const step = (from: string, by: 1 | -1) => {
    const next = keys[keys.indexOf(from) + by];
    if (next !== undefined) drawn.current.get(next)?.focus();
  };

  // An arrow is spent at either end too, so it never scrolls the page instead.
  const run = (command: RowCommand, row: Row): boolean => {
    if (command === "down" || command === "up") {
      step(rowKey(row), command === "down" ? 1 : -1);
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
      ref: (node) => {
        if (node) drawn.current.set(key, node);
        else drawn.current.delete(key);
      },
      onFocus: () => setHeld(key),
      onKeyDown: (event) => {
        // A control inside the row answers its own keys.
        if (event.target !== event.currentTarget) {
          return;
        }
        const command = rowCommand(event.nativeEvent);
        if (command && run(command, row)) {
          event.preventDefault();
        }
      },
    };
  };
}
