// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { LETTERS, LETTERS_BOX } from "./daily.wordmark.outline";

/** "Margince Daily" as the paper's nameplate. The name is said once, by the heading around it. */
export function DailyWordmark() {
  const { x, y, width, height } = LETTERS_BOX;
  return (
    <svg
      className="daily-wordmark"
      viewBox={`${x} ${y} ${width} ${height}`}
      aria-hidden="true"
    >
      <path d={LETTERS} />
    </svg>
  );
}
