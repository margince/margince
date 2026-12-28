// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import {
  CELL_ASIDE_CLASS,
  CELL_GLOSS_CLASS,
  CELL_STRIP_CLASS,
} from "./listtable.floors";

/**
 * Several pills in one cell, on the row's one line: a second line would push
 * every row below it down. What does not fit ends in an ellipsis, text before
 * badges (why, in listtable.css). A `<span>`, so a column renderer returns it
 * wherever it returns text; a column with one value keeps its own layout.
 */
export function CellStrip({ children }: Readonly<{ children: ReactNode }>) {
  return <span className={CELL_STRIP_CLASS}>{children}</span>;
}

/**
 * A caption line under a figure that explains it, such as the amount it
 * converts to. It wraps at its spaces in a narrow column. So a long gloss never
 * widens the column past what its figure needs, nor the table past its box.
 */
export function CellGloss({
  children,
  title,
}: Readonly<{ children: ReactNode; title?: string }>) {
  return (
    <span className={`t-caption ${CELL_GLOSS_CLASS}`} title={title}>
      {children}
    </span>
  );
}

/**
 * A figure with what stands before it on its line, such as the faces a count
 * is about. The figure keeps the cell's end edge, and the aside raises the
 * column's floor by at most `ASIDE_FLOOR_CAP`. Past that it is cut, never the
 * figure. The figure comes first in the DOM, so a screen reader hears the
 * value before the aside.
 */
export function CellAside({
  figure,
  children,
}: Readonly<{ figure: ReactNode; children: ReactNode }>) {
  return (
    <span className="lt-beside">
      <span>{figure}</span>
      <span className={CELL_ASIDE_CLASS}>{children}</span>
    </span>
  );
}
