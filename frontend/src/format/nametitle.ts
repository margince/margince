// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The server keeps the same three lists in
// `backend/internal/shared/kernel/draftfloor/nametitle.go`.

/** Titles that count when written with a dot, lower-cased, without the dot. */
export const NAME_TITLES: ReadonlySet<string> = new Set([
  "dr",
  "prof",
  "mag",
  "ing",
  "dipl",
  "mr",
  "mrs",
  "ms",
  "ths",
  "ts",
  "pgs",
  "gs",
]);

/** Titles that count without a dot too. "Mag" and "Ing" are also first names. */
export const UNDOTTED_TITLES: ReadonlySet<string> = new Set([
  "dr",
  "prof",
  "mr",
  "mrs",
  "ms",
]);

/** What may follow a title ("Dr. rer. nat."), in lower case: "C." is an initial. */
export const DEGREE_PARTS: ReadonlySet<string> = new Set([
  "med",
  "dent",
  "vet",
  "rer",
  "nat",
  "phil",
  "jur",
  "iur",
  "oec",
  "pol",
  "techn",
  "habil",
  "h",
  "c",
]);

const everyPartIn = (
  word: string,
  separator: RegExp,
  list: ReadonlySet<string>,
) => word.split(separator).every((part) => part === "" || list.has(part));

function isTitle(word: string): boolean {
  const lower = word.toLowerCase();
  return lower.includes(".")
    ? everyPartIn(lower, /[.-]/, NAME_TITLES)
    : UNDOTTED_TITLES.has(lower);
}

const isDegree = (word: string) =>
  word.includes(".") && everyPartIn(word, /\./, DEGREE_PARTS);

/** The words of a name after its leading titles; empty for a title alone. */
export function withoutTitles(words: readonly string[]): readonly string[] {
  const start = words.findIndex(
    (word, index) => !isTitle(word) && !(index > 0 && isDegree(word)),
  );
  return start < 0 ? [] : words.slice(start);
}

/** The first word of a name after its titles, or "" when nothing is left. */
export function firstWordOfName(name: string): string {
  return withoutTitles(name.trim().split(/\s+/))[0] ?? "";
}
