// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { canonical } from "../lib/factview";

const wordsOf = (text: string) => canonical(text).split(" ").filter(Boolean);

/** The text a value was read from, or undefined when it adds no word to it. */
export function tellingQuote(
  snippet: string | null | undefined,
  value: string,
): string | undefined {
  if (!snippet) {
    return undefined;
  }
  const held = new Set(wordsOf(value));
  return wordsOf(snippet).some((word) => !held.has(word)) ? snippet : undefined;
}
