// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { graphemes } from "../../lib/charactercount";

// How much of the term an empty answer repeats. A pasted paragraph is still
// the reader's search, but the sentence about it must stay a sentence.
const ECHO_MAX = 80;

/** The term as an empty answer repeats it, cut with an ellipsis past ECHO_MAX. */
export function echoedQuery(q: string): string {
  const characters = graphemes(q);
  return characters.length > ECHO_MAX
    ? `${characters.slice(0, ECHO_MAX).join("")}…`
    : q;
}
