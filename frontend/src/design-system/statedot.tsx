// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { HomeMark } from "../lib/homedealrow";
import "./statedot.css";

/** The dot before a work item's state word, coloured by Home's state rules. */
export function StateDot({ mark }: Readonly<{ mark: HomeMark }>) {
  return <i className="state-dot" data-mark={mark} aria-hidden="true" />;
}

/** A front page prints its marks: filled for work that needs the reader, open
 *  for work that waits, an asterisk for what Margince suggests. */
const GLYPH: Readonly<Record<HomeMark, string>> = {
  act_now: "■",
  review: "◆",
  suggested: "*",
  scheduled: "□",
  waiting: "◇",
  other: "",
};

/** The printed mark before a story's state word on a front page. */
export function StateGlyph({ mark }: Readonly<{ mark: HomeMark }>) {
  const glyph = GLYPH[mark];
  if (glyph === "") return null;
  return (
    <span className="state-glyph" data-mark={mark} aria-hidden="true">
      {glyph}
    </span>
  );
}
