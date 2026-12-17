// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Where a carried card aims: the board measured once at lift, and the
// transforms that make room for the card wherever the pointer takes it.

/** The wrapper a board draws around each card; its first child is the card. */
export const CARD_SELECTOR = "[data-board-card]";
const EDGE_PX = 72;
const SCROLL_STEP_PX = 18;

export type Slot = { el: HTMLElement; id: string; top: number; height: number };
export type Column = {
  el: HTMLElement;
  stage: string;
  rect: DOMRect;
  collapsed: boolean;
  firstTop: number;
  gap: number;
  cards: Slot[];
};
export type Target = { column: Column; index: number };
export type Drag = {
  id: string;
  card: HTMLElement;
  lift: HTMLElement;
  copy: HTMLElement;
  slot: HTMLElement;
  width: number;
  height: number;
  grabX: number;
  grabY: number;
  x: number;
  y: number;
  lastX: number;
  speed: number;
  columns: Column[];
  scrollLeft0: number;
  home: Column;
  homeIndex: number;
  target: Target | null;
  frame: number;
  scroll: number;
};

function cardsIn(column: HTMLElement): Slot[] {
  const top = column.getBoundingClientRect().top + column.clientTop;
  return [...column.querySelectorAll<HTMLElement>(`:scope > ${CARD_SELECTOR}`)]
    .map((wrapper) => ({ wrapper, el: wrapper.firstElementChild }))
    .flatMap(({ wrapper, el }) => {
      if (!(el instanceof HTMLElement)) return [];
      const box = el.getBoundingClientRect();
      return [
        {
          el,
          id: wrapper.dataset.boardCard ?? "",
          top: box.top - top + column.scrollTop,
          height: box.height,
        },
      ];
    });
}

export function measure(board: HTMLElement): Column[] {
  return [...board.querySelectorAll<HTMLElement>("[data-stage]")].map((el) => {
    const rect = el.getBoundingClientRect();
    const style = getComputedStyle(el);
    const gap = Number.parseFloat(style.rowGap) || 0;
    // The sticky head keeps its place in the flow, so its height says where
    // the first card starts whatever the column's scroll.
    const head = el.querySelector(".board-col-top")?.getBoundingClientRect();
    const headBottom =
      (Number.parseFloat(style.paddingTop) || 0) + (head?.height ?? 0);
    return {
      el,
      stage: el.dataset.stage ?? "",
      rect,
      collapsed: el.classList.contains("board-col-collapsed"),
      firstTop: headBottom + gap,
      gap,
      cards: cardsIn(el),
    };
  });
}

// Where each card of a column sits once the carried card has left it.
export function restingTops(column: Column, carried: string): number[] {
  const tops: number[] = [];
  let top = column.firstTop;
  for (const card of column.cards) {
    if (card.id === carried) continue;
    tops.push(top);
    top += card.height + column.gap;
  }
  tops.push(top);
  return tops;
}

// The slot nearest the carried card's centre. Measured against slots, not card
// midpoints, so a card held over its own place keeps it.
function nearestIndex(tops: number[], centre: number, height: number) {
  let index = 0;
  let best = Number.POSITIVE_INFINITY;
  tops.forEach((top, at) => {
    const distance = Math.abs(top + height / 2 - centre);
    if (distance < best) {
      best = distance;
      index = at;
    }
  });
  return index;
}

export function retarget(drag: Drag, board: HTMLElement) {
  const shift = board.scrollLeft - drag.scrollLeft0;
  const column = drag.columns.find(
    (each) =>
      drag.x >= each.rect.left - shift &&
      drag.x < each.rect.right - shift &&
      drag.y >= each.rect.top &&
      drag.y < each.rect.bottom,
  );
  if (!column) return aim(drag, null);
  if (column === drag.home) {
    return aim(drag, { column, index: drag.homeIndex });
  }
  if (column.collapsed) return aim(drag, { column, index: 0 });
  const centre =
    drag.y -
    drag.grabY +
    drag.height / 2 -
    column.rect.top -
    column.el.clientTop +
    column.el.scrollTop;
  const tops = restingTops(column, drag.id);
  aim(drag, { column, index: nearestIndex(tops, centre, drag.height) });
}

function aim(drag: Drag, target: Target | null) {
  const was = drag.target;
  if (was?.column === target?.column && was?.index === target?.index) return;
  drag.target = target;
  if (was && was.column !== target?.column) {
    was.column.el.classList.remove("droptarget");
  }
  for (const column of drag.columns) shiftCards(drag, column);
  if (!target || target.column.collapsed) {
    drag.slot.classList.remove("board-slot-on");
    if (target) target.column.el.classList.add("droptarget");
    return;
  }
  if (target.column !== drag.home) target.column.el.classList.add("droptarget");
  const top = restingTops(target.column, drag.id)[target.index] ?? 0;
  if (drag.slot.parentElement !== target.column.el) {
    // A slot arriving in a new column appears in place instead of sliding in.
    drag.slot.classList.remove("board-slot-on");
    drag.slot.style.transition = "none";
    target.column.el.append(drag.slot);
    drag.slot.style.transform = `translate3d(0, ${top}px, 0)`;
    drag.slot.getBoundingClientRect();
    drag.slot.style.transition = "";
  }
  drag.slot.style.transform = `translate3d(0, ${top}px, 0)`;
  drag.slot.classList.add("board-slot-on");
}

// Each card slides to close the carried card's gap, then opens one where it aims.
function shiftCards(drag: Drag, column: Column) {
  const tops = restingTops(column, drag.id);
  const aimed = drag.target?.column === column ? drag.target.index : -1;
  let at = 0;
  for (const card of column.cards) {
    if (card.id === drag.id) continue;
    const opened = aimed >= 0 && at >= aimed ? drag.height + column.gap : 0;
    const offset = (tops[at] ?? card.top) - card.top + opened;
    card.el.style.transform = offset ? `translate3d(0, ${offset}px, 0)` : "";
    at += 1;
  }
}

// Scrolls the board, or the column under the pointer, while a card nears an edge.
export function scrollEdges(drag: Drag, board: HTMLElement) {
  const box = board.getBoundingClientRect();
  const pull = (pos: number, start: number, end: number) => {
    if (pos > end - EDGE_PX)
      return Math.min(1, (pos - end + EDGE_PX) / EDGE_PX);
    if (pos < start + EDGE_PX)
      return -Math.min(1, (start + EDGE_PX - pos) / EDGE_PX);
    return 0;
  };
  const across = pull(drag.x, box.left, box.right);
  const column = drag.target?.column;
  const down = column ? pull(drag.y, column.rect.top, column.rect.bottom) : 0;
  const before = board.scrollLeft + (column?.el.scrollTop ?? 0);
  if (across) board.scrollLeft += across * SCROLL_STEP_PX;
  if (down && column) column.el.scrollTop += down * SCROLL_STEP_PX;
  return board.scrollLeft + (column?.el.scrollTop ?? 0) !== before;
}

export function landingBox(drag: Drag, target: Target): DOMRect {
  if (target.column.collapsed) {
    const box = target.column.el.getBoundingClientRect();
    return new DOMRect(box.left, box.top, box.width, drag.height);
  }
  return drag.slot.getBoundingClientRect();
}
