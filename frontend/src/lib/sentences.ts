// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A sentence ends where a stop is followed by a space and a capital letter,
// save the stop of a title before a name.
const SENTENCE_END =
  /(?<!\b(?:Dr|Prof|Mr|Mrs|Ms|Hr|Fr|Dipl|Ing))[.!?]\s+(?=\p{Lu})/gu;

/**
 * One sentence of a server's reason, apart from the rest of it. A reason that
 * opens with its fact gives its "first" sentence, one that ends in an ask its
 * "last". A reason of one sentence has no rest.
 */
export function oneSentence(
  text: string,
  which: "first" | "last",
): Readonly<{ said: string; rest?: string }> {
  const ends = [...text.matchAll(SENTENCE_END)].map(
    (end) => end.index + end[0].length,
  );
  const cut = which === "first" ? ends[0] : ends.at(-1);
  if (!cut) {
    return { said: text };
  }
  const before = text.slice(0, cut).trim();
  const after = text.slice(cut);
  return which === "first"
    ? { said: before, rest: after }
    : { said: after, rest: before };
}
