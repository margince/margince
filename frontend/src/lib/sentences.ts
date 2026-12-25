// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A sentence ends where a stop is followed by a space and a capital letter. The
// stop of a title or an initial in a name ends nothing.
const SENTENCE_END =
  /(?<!\b(?:Dr|Prof|Mr|Mrs|Ms|Hr|Fr|Dipl|Ing)|(?<!\p{L})\p{Lu})[.!?]\s+(?=\p{Lu})/gu;

/**
 * One sentence of a server's reason, apart from the rest of it. A reason that
 * opens with its fact gives its "first" sentence, one that ends in an ask its
 * "last". A reason of one sentence has no rest. After a colon stands a subject
 * somebody typed, and its stops end nothing.
 */
export function oneSentence(
  text: string,
  which: "first" | "last",
): Readonly<{ said: string; rest?: string }> {
  const [ours = ""] = text.split(": ", 1);
  const ends = [...ours.matchAll(SENTENCE_END)].map(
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
