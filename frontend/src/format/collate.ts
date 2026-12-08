// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Locale } from "../i18n";
import { INTL_LOCALE } from "./format";
import { collator } from "./formatters";

// Two ways to order strings, and the whole point of this file is that a caller
// has to SAY which one it means.
//
// `String.prototype.localeCompare` reads as the careful choice and is the wrong
// default twice over. Called bare it sorts by the BROWSER's guessed locale,
// which is neither the reader's setting nor stable between two colleagues
// looking at the same list. Called with a locale it is right for a name and
// wrong for a key, because a key sorted per-locale keys differently per reader.
//
// So neither answer generalises, which is why there is no single helper here.
// A site picks `forReader` or `stable`, and the name it calls is the record of
// which kind of string it holds.

/**
 * Order two strings the way THIS READER expects to see them.
 *
 * For anything a reader reads as a list of names — contacts, companies, teams,
 * labels. A German reader expects `ä` beside `a`; a Vietnamese reader expects
 * the tone-marked vowels in their own order. Both differ from code-unit order,
 * where `Ä` lands after `Z`.
 *
 * The collator is built per locale and cached, because constructing one costs
 * more than the comparison and a sort calls this O(n log n) times.
 */
export function forReader(a: string, b: string, locale: Locale): number {
  return collator(locale).compare(a, b);
}

/**
 * Order two strings IDENTICALLY for everyone, forever.
 *
 * For a machine key, an id, an ISO timestamp, a currency code, an enum value —
 * and for the tiebreaker that keeps a sort from re-ordering itself between two
 * reads of the same data. Code-unit order is not human alphabetical order, and
 * that is not a defect here: nobody reads this as an alphabet, and being the
 * same everywhere is the only property that matters.
 *
 * Spelled out rather than delegating to `localeCompare(a, b, "en")`. So the
 * gate in census/rules/one-locale.census.ts can refuse every bare
 * `localeCompare` in the tree without this file having to be its exception.
 */
export function stable(a: string, b: string): number {
  if (a < b) {
    return -1;
  }
  return a > b ? 1 : 0;
}

/**
 * Fold a string for MATCHING, identically on every machine.
 *
 * `toLocaleLowerCase` folds per locale — Turkish maps `I` to a dotless `ı` —
 * so a needle folded under one locale stops matching a haystack folded under
 * another. A search is a comparison between two strings this product holds, not
 * a sentence anybody reads, so it wants the invariant fold on both sides.
 */
export function foldForMatch(value: string): string {
  return value.toLowerCase();
}

// Folded both ways, or "Zurucksetzen" misses "Zurücksetzen" while the reverse
// works. `đ` has no decomposition, so it maps to the `d` a reader types for it.
// Compatibility forms too: a full-width "ａｎｎａ" from an East Asian keyboard
// finds "anna".
export function foldForSearch(value: string): string {
  return foldForMatch(
    value.normalize("NFKD").replace(/\p{Diacritic}/gu, ""),
  ).replaceAll("đ", "d");
}

/** The folded words of a query, each of which a match must hold. */
export function searchWords(query: string): readonly string[] {
  return foldForSearch(query)
    .split(/\s+/)
    .filter((word) => word !== "");
}

/** Whether every word lands in one or another of `fields`. */
export function holdsEveryWord(
  words: readonly string[],
  fields: readonly string[],
): boolean {
  return everyWordLands(words, fields, (field, word) => field.includes(word));
}

/** Whether every word begins a word of one or another of `fields`. */
export function holdsEveryWordStart(
  words: readonly string[],
  fields: readonly string[],
): boolean {
  return everyWordLands(words, fields, beginsAWord);
}

function everyWordLands(
  words: readonly string[],
  fields: readonly string[],
  lands: (field: string, word: string) => boolean,
): boolean {
  if (words.length === 0) {
    return true;
  }
  const folded = fields.map(foldForSearch);
  return words.every((word) => folded.some((field) => lands(field, word)));
}

const WORD_CHARACTER = /[\p{L}\p{N}]/u;

// A word may itself hold a separator ("e-mail", "http.port"), so the field is
// searched whole rather than split into words first.
function beginsAWord(field: string, word: string): boolean {
  for (
    let at = field.indexOf(word);
    at >= 0;
    at = field.indexOf(word, at + 1)
  ) {
    if (at === 0 || !WORD_CHARACTER.test(field.charAt(at - 1))) {
      return true;
    }
  }
  return false;
}

/** A stretch of a displayed string, as offsets into it. */
export type TextSpan = Readonly<{ start: number; end: number }>;

/**
 * Where the query's words begin a word of `text`, as offsets into the text as
 * displayed, so a row can mark what matched. Folded one code point at a time,
 * which keeps each folded offset tied to the character it came from.
 */
export function wordStartSpans(text: string, query: string): TextSpan[] {
  const words = searchWords(query);
  if (words.length === 0) return [];
  let folded = "";
  const origin: number[] = [];
  const originEnd: number[] = [];
  let offset = 0;
  for (const character of text) {
    const piece = foldForSearch(character);
    folded += piece;
    for (let k = 0; k < piece.length; k++) {
      origin.push(offset);
      originEnd.push(offset + character.length);
    }
    offset += character.length;
  }
  // Lower case depends on context (a word-final Σ is ς), so search the text
  // folded whole, as matching does, wherever it lines up unit for unit.
  const whole = foldForSearch(text);
  if (whole.length === folded.length) folded = whole;
  const spans: TextSpan[] = [];
  for (const word of words) {
    for (
      let at = folded.indexOf(word);
      at >= 0;
      at = folded.indexOf(word, at + 1)
    ) {
      if (at === 0 || !WORD_CHARACTER.test(folded.charAt(at - 1))) {
        spans.push({
          start: origin[at] ?? 0,
          end: originEnd[at + word.length - 1] ?? text.length,
        });
      }
    }
  }
  return mergeSpans(spans);
}

function mergeSpans(spans: TextSpan[]): TextSpan[] {
  const sorted = [...spans].sort((a, b) => a.start - b.start);
  const merged: TextSpan[] = [];
  for (const span of sorted) {
    const last = merged.at(-1);
    if (last && span.start <= last.end) {
      merged[merged.length - 1] = {
        start: last.start,
        end: Math.max(last.end, span.end),
      };
    } else {
      merged.push(span);
    }
  }
  return merged;
}

/**
 * A sentence written as a CONTINUATION, made to open a line instead.
 *
 * "sorted by Name" is written lowercase because it almost always continues a
 * count ("1–25 of 196 companies, sorted by Name"). When the count is withheld
 * it becomes the whole line, and a line may not open lowercase — so the first
 * character is recased rather than the words being translated a second time,
 * which also leaves a script with no case alone.
 *
 * The READER's locale, through `INTL_LOCALE` like every other rendering here:
 * Turkish maps `i` to `İ` and everywhere else to `I`, so the machine's own
 * locale leaking in would capitalise a Turkish sentence as an English one.
 */
export function openingCase(sentence: string, locale: Locale): string {
  return (
    sentence.charAt(0).toLocaleUpperCase(INTL_LOCALE[locale]) +
    sentence.slice(1)
  );
}
