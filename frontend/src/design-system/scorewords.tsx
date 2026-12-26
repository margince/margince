// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import "./scorewords.css";

/**
 * A score set as type: its name, the figure in bold, and what it counts to.
 * For a page that reads, where a ring beside every row would be a picture too
 * many. `meter` underlines it with a thin line that fills to `percent`.
 * Stands in a `ReadOnlyValue`, which carries the reason; the dotted line under
 * the words says that there is one.
 */
export function ScoreWords({
  children,
  figure,
  after,
  percent,
  meter = false,
}: Readonly<{
  /** The score's name. */
  children: ReactNode;
  /** The figure as the reader's locale writes it. */
  figure: string;
  after?: string;
  /** 0 to 100, for the meter. */
  percent: number;
  meter?: boolean;
}>) {
  return (
    <span className="score-words t-num" data-meter={meter || undefined}>
      {children} <b>{figure}</b>
      {after && <> {after}</>}
      {meter && (
        <svg
          className="score-words-meter"
          viewBox="0 0 100 2"
          preserveAspectRatio="none"
          aria-hidden="true"
        >
          <rect width="100" height="2" />
          <rect width={percent} height="2" />
        </svg>
      )}
    </span>
  );
}
