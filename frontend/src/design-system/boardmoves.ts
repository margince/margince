// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type RefObject, useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { CARD_SELECTOR } from "./boardaim";
import {
  type BoardLanding,
  type BoardMotion,
  boardMotion,
  useBoardDrag,
} from "./boarddrag";
import { usePrefersReducedMotion } from "./motion";
import type { BoardColumn, BoardRecord } from "./pipelineboard";

/** A card dropped in a column, held there until the board's data says so. */
export type HeldMove = BoardLanding & Readonly<{ saved: boolean }>;

/** The columns as the reader left them: each held card moved to where it was dropped. */
export function withHeldMoves<
  Record extends BoardRecord,
  Column extends BoardColumn<Record>,
>(columns: readonly Column[], held: readonly HeldMove[]): Column[] {
  if (held.length === 0) return [...columns];
  const carried = new Set(held.map((move) => move.cardId));
  const records = new Map(
    columns
      .flatMap((column) => column.deals)
      .map((record) => [record.id, record]),
  );
  return columns.map((column) => {
    const deals = column.deals.filter((record) => !carried.has(record.id));
    const arriving = held
      .filter((move) => move.stage === column.stage)
      .toSorted((a, b) => a.index - b.index);
    for (const move of arriving) {
      const record = records.get(move.cardId);
      if (record) deals.splice(Math.min(move.index, deals.length), 0, record);
    }
    return { ...column, deals };
  });
}

// A saved move stops being held once the data shows the card in its new column,
// or no longer shows it at all.
function stillHeld(
  columns: readonly BoardColumn<BoardRecord>[],
  held: readonly HeldMove[],
) {
  const stageOf = new Map(
    columns.flatMap((column) =>
      column.deals.map((record) => [record.id, column.stage] as const),
    ),
  );
  return held.filter((move) => {
    const stage = stageOf.get(move.cardId);
    return !move.saved || (stage !== undefined && stage !== move.stage);
  });
}

/**
 * The board's carried cards. It runs the drag and holds each dropped card in
 * place while its move is saved. Cards glide when the saved data arrives.
 */
export function useMoves<
  Record extends BoardRecord,
  Column extends BoardColumn<Record>,
>({
  board,
  columns,
  onMove,
}: Readonly<{
  board: RefObject<HTMLElement | null>;
  columns: readonly Column[];
  onMove?: (record: Record, column: Column) => Promise<boolean> | boolean;
}>) {
  const reduced = usePrefersReducedMotion();
  const [held, setHeld] = useState<readonly HeldMove[]>([]);
  const [seen, setSeen] = useState(columns);
  // New data is the only thing that ends a hold, so it is checked as it arrives.
  if (held.length > 0 && seen !== columns) {
    setSeen(columns);
    const kept = stillHeld(columns, held);
    if (kept.length !== held.length) setHeld(kept);
  }
  const answer = (cardId: string, moved: boolean) =>
    setHeld((was) =>
      moved
        ? was.map((move) =>
            move.cardId === cardId ? { ...move, saved: true } : move,
          )
        : was.filter((move) => move.cardId !== cardId),
    );
  const land = (landing: BoardLanding) => {
    const column = columns.find((each) => each.stage === landing.stage);
    const record = columns
      .flatMap((each) => each.deals)
      .find((each) => each.id === landing.cardId);
    if (!onMove || !column || !record) return;
    flushSync(() =>
      setHeld((was) => [
        ...was.filter((move) => move.cardId !== landing.cardId),
        { ...landing, saved: false },
      ]),
    );
    Promise.resolve(onMove(record, column)).then(
      (moved) => answer(landing.cardId, moved),
      () => answer(landing.cardId, false),
    );
  };
  useBoardDrag(board, { land, reduced });
  useCardGlide(board, held.length > 0, reduced);
  return withHeldMoves<Record, Column>(columns, held);
}

type Spot = { x: number; y: number };

function spots(board: HTMLElement) {
  const origin = board.getBoundingClientRect();
  const found = new Map<string, Spot>();
  for (const wrapper of board.querySelectorAll<HTMLElement>(CARD_SELECTOR)) {
    const card = wrapper.firstElementChild;
    const column = wrapper.closest<HTMLElement>("[data-stage]");
    const id = wrapper.dataset.boardCard;
    if (!(card instanceof HTMLElement) || !column || !id) continue;
    const box = card.getBoundingClientRect();
    const top = column.getBoundingClientRect().top;
    found.set(id, {
      x: box.left - origin.left + board.scrollLeft,
      y: box.top - top + column.scrollTop,
    });
  }
  return found;
}

function glide(
  board: HTMLElement,
  before: Map<string, Spot>,
  now: Map<string, Spot>,
  motion: BoardMotion,
) {
  for (const wrapper of board.querySelectorAll<HTMLElement>(CARD_SELECTOR)) {
    const id = wrapper.dataset.boardCard ?? "";
    const from = before.get(id);
    const to = now.get(id);
    const card = wrapper.firstElementChild;
    if (!from || !to || !(card instanceof HTMLElement)) continue;
    const dx = from.x - to.x;
    const dy = from.y - to.y;
    if (!dx && !dy) continue;
    card.animate(
      [{ transform: `translate(${dx}px, ${dy}px)` }, { transform: "none" }],
      { duration: motion.ms, easing: motion.easing },
    );
  }
}

/**
 * Glides cards to where a re-render put them, while `watching`. A landed card
 * waits where it was dropped until the server answers. The answer may sort it
 * elsewhere or send it back, and either should read as a move.
 */
function useCardGlide(
  board: RefObject<HTMLElement | null>,
  watching: boolean,
  reduced: boolean,
) {
  const last = useRef<Map<string, Spot> | null>(null);
  useLayoutEffect(() => {
    const el = board.current;
    if (!el || (!watching && !last.current)) return;
    const now = spots(el);
    const before = last.current;
    last.current = watching ? now : null;
    const motion = boardMotion(el, reduced);
    if (before && motion.ms) glide(el, before, now, motion);
  });
}
