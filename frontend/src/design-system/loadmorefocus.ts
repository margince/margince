// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type MouseEvent, type RefObject, useCallback, useRef } from "react";
import { useFocusHandoff } from "./focushandoff";
import { inClosedPart } from "./fold";
import { pointerPressed } from "./toastfocus";

// Each shape a paged list draws one record in.
const ROW = "tbody > tr, li, .panel-row, .settingrow, .board-card, .file-chip";

/** The list a press asked to grow, and the rows it held at that moment. */
type ListAtPress = Readonly<{
  list: HTMLElement;
  rows: ReadonlySet<HTMLElement>;
}>;

const rowsIn = (list: HTMLElement) => [
  ...list.querySelectorAll<HTMLElement>(ROW),
];

// A caller may wrap the button in a band of its own, so the list is whatever
// box first holds something above it.
function listAbove(button: HTMLElement): HTMLElement | null {
  let edge = button;
  while (edge.previousElementSibling === null && edge.parentElement) {
    edge = edge.parentElement;
  }
  return edge.parentElement;
}

function listAtPress(button: HTMLElement): ListAtPress | null {
  const list = listAbove(button);
  return list && { list, rows: new Set(rowsIn(list)) };
}

// The first row of the last run of new ones: it stands where the button stood.
// New rows in a group further up can be out of view, and nothing scrolls to them.
function landingIn({ list, rows: before }: ListAtPress): HTMLElement {
  const rows = rowsIn(list).filter((row) => !inClosedPart(row));
  const end = rows.findLastIndex((row) => !before.has(row));
  const start =
    rows.findLastIndex((row, at) => at < end && before.has(row)) + 1;
  const added = rows.slice(start, end + 1);
  const [first] = added;
  if (first === undefined) {
    return lastRecord(list, rows);
  }
  // A new group is a row that holds rows, and those are what the list focuses.
  const record = added.find(
    (row) => first.contains(row) && row.hasAttribute("tabindex"),
  );
  return record ?? first;
}

// A record can hold rows of its own, such as the fields a change touched.
function lastRecord(
  list: HTMLElement,
  rows: readonly HTMLElement[],
): HTMLElement {
  const last = rows.at(-1);
  const record = last?.closest<HTMLElement>(`:is(${ROW})[tabindex]`);
  return (record && list.contains(record) ? record : last) ?? list;
}

// Most rows take no focus of their own, so one does only while it holds it.
function madeFocusable(target: HTMLElement): HTMLElement {
  if (target.tabIndex >= 0 || target.hasAttribute("tabindex")) {
    return target;
  }
  target.tabIndex = -1;
  target.dataset.pageLanding = "";
  const left = () => {
    // A window that loses focus blurs the row too, and hands focus back to it.
    if (document.activeElement === target) return;
    target.removeEventListener("blur", left);
    target.removeAttribute("tabindex");
    delete target.dataset.pageLanding;
  };
  target.addEventListener("blur", left);
  return target;
}

/**
 * Keeps the reader's place when a list's last page takes its "Load more" away.
 * Give the result each press. After a press by key, focus still on the button
 * lands on the first row of the last run of new ones. A page that brought none
 * sends it to the last row. A pointer press moves no focus.
 */
export function useLoadMoreFocus(
  button: RefObject<HTMLButtonElement | null>,
): (press: MouseEvent<HTMLButtonElement>) => void {
  const pressed = useRef<ListAtPress | null>(null);
  useFocusHandoff(
    button,
    () =>
      pressed.current?.list.isConnected
        ? madeFocusable(landingIn(pressed.current))
        : null,
    { preventScroll: true, afterCommit: true },
  );
  return useCallback((press) => {
    pressed.current = pointerPressed(press)
      ? null
      : listAtPress(press.currentTarget);
  }, []);
}
