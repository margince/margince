// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The server keeps the same lists in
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
  "kfm",
  "kffr",
  "inf",
  "psych",
  "wirt",
  "ir",
  "drs",
  "univ",
  "theol",
  "fh",
  "pd",
]);

/** Titles that count without a dot too. "Mag" and "Ing" are also first names. */
export const UNDOTTED_TITLES: ReadonlySet<string> = new Set([
  "dr",
  "drs",
  "prof",
  "dipl",
  "mr",
  "mrs",
  "ms",
  "ths",
  "pgs",
]);

/** Titles no degree follows: "Mr Phil Collins" has the first name Phil. */
export const ADDRESS_FORMS: ReadonlySet<string> = new Set(["mr", "mrs", "ms"]);

/** What may follow a title ("Dr. rer. nat.", "Dr med"), in lower case: "C." is an initial. */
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
  "theol",
  "univ",
  "sc",
  "mult",
]);

/** Words that open a surname ("van Dijk"), lower-cased. */
export const SURNAME_PARTICLES: ReadonlySet<string> = new Set([
  "van",
  "von",
  "der",
  "den",
  "de",
  "del",
  "della",
  "di",
  "da",
  "dos",
  "das",
  "le",
  "la",
  "du",
  "ter",
  "ten",
  "zu",
  "af",
  "av",
  "bin",
  "bint",
  "al",
]);

const everyPartIn = (
  word: string,
  separator: RegExp,
  list: ReadonlySet<string>,
) => word.split(separator).every((part) => part === "" || list.has(part));

// "Ing" needs no dot after an academic title, as in "Dipl Ing" or "Dipl-Ing".
function isTitle(word: string, afterAcademic: boolean): boolean {
  const lower = word.toLowerCase();
  const [first = ""] = lower.split("-");
  if (!afterAcademic && !lower.includes(".") && !UNDOTTED_TITLES.has(first)) {
    return false;
  }
  return /[^-]/.test(lower) && everyPartIn(lower, /[.-]/, NAME_TITLES);
}

// A single letter needs its dot, or an initial would read as a degree.
const isDegree = (word: string) =>
  word.includes(".")
    ? everyPartIn(word, /\./, DEGREE_PARTS)
    : word.length > 1 && DEGREE_PARTS.has(word);

/** The words of a name after its leading titles; empty for a title alone. */
export function withoutTitles(words: readonly string[]): readonly string[] {
  let academic = false;
  for (const [index, word] of words.entries()) {
    if (isTitle(word, academic)) {
      academic ||= !ADDRESS_FORMS.has(
        word.toLowerCase().replace(/^\.+|\.+$/g, ""),
      );
    } else if (!academic || !isDegree(word)) {
      return words.slice(index);
    }
  }
  return [];
}

/**
 * Whether the words left after the titles are a surname with no first name.
 * Untitled, only a lower-case particle says so: "Van" and "Al" are first names.
 */
export function isSurnameAlone(
  rest: readonly string[],
  titled: boolean,
): boolean {
  const [first = "", ...others] = rest;
  if (others.length === 0) {
    return titled && first !== "";
  }
  const lower = first.toLowerCase();
  return SURNAME_PARTICLES.has(lower) && (titled || first === lower);
}

/** What a screen calls someone: a surname alone whole, else the first word after the titles. */
export function shortNameOf(name: string): string {
  const words = name.trim().split(/\s+/);
  const rest = withoutTitles(words);
  return isSurnameAlone(rest, rest.length < words.length)
    ? rest.join(" ")
    : (rest[0] ?? "");
}
