// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { fireEvent } from "@testing-library/react";

// The test DOM lays nothing out, so each column and card is given the box a
// browser would draw: columns side by side, cards stacked down each one.
const COLUMN_WIDTH = 300;
const CARD_HEIGHT = 100;
const FIRST_CARD_TOP = 120;

function box(
  element: Element,
  left: number,
  top: number,
  width: number,
  height: number,
) {
  Object.defineProperty(element, "getBoundingClientRect", {
    configurable: true,
    value: () => new DOMRect(left, top, width, height),
  });
}

function layOut(board: Element) {
  const columns = [...board.querySelectorAll("[data-stage]")];
  box(board, 0, 0, columns.length * COLUMN_WIDTH, 2000);
  columns.forEach((column, at) => {
    const left = at * COLUMN_WIDTH;
    box(column, left, 0, COLUMN_WIDTH, 2000);
    const sub = column.querySelector(".board-col-sub");
    if (sub) box(sub, left, 60, COLUMN_WIDTH, FIRST_CARD_TOP - 68);
    const cards = column.querySelectorAll(":scope > [data-board-card] > *");
    for (const [row, card] of [...cards].entries()) {
      const top = FIRST_CARD_TOP + row * (CARD_HEIGHT + 8);
      box(card, left + 12, top, COLUMN_WIDTH - 24, CARD_HEIGHT);
    }
  });
}

function pointerAt(clientX: number, clientY: number) {
  return { clientX, clientY, button: 0, pointerType: "mouse" };
}

/** Presses a card, or a part of it, and moves past the drag threshold. */
export function liftCard(cardId: string, grip?: Element) {
  const board = document.querySelector(".board");
  if (!board) throw new Error("no board on screen");
  layOut(board);
  const card = board.querySelector(`[data-board-card="${cardId}"] > *`);
  if (!card) throw new Error(`no card ${cardId} on the board`);
  const from = card.getBoundingClientRect();
  fireEvent.pointerDown(grip ?? card, pointerAt(from.left + 20, from.top + 20));
  fireEvent.pointerMove(window, pointerAt(from.left + 60, from.top + 20));
}

/**
 * Carries a card to a column the way a reader's pointer does: press, move past
 * the drag threshold, then release over the column.
 */
export function carryCard(cardId: string, stage: string, grip?: Element) {
  liftCard(cardId, grip);
  const column = document.querySelector(`.board [data-stage="${stage}"]`);
  if (!column) throw new Error(`no column for stage ${stage}`);
  const to = column.getBoundingClientRect();
  const over = pointerAt(to.left + to.width / 2, FIRST_CARD_TOP + 20);
  fireEvent.pointerMove(window, over);
  fireEvent.pointerUp(window, over);
}
