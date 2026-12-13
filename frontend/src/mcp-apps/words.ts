// The words an embedded view shows. Each entry holds English, German and
// Vietnamese side by side. A view takes its language from the host browser and
// carries nothing from the app's own catalog.

import { pluralCategory } from "../format/plural";
import type { Locale } from "../i18n/locale";
import { FORECAST } from "./words.forecast";
import { SHARED } from "./words.shared";
import { VIEWS } from "./words.views";

/** One phrase in the three languages, in the order `LANGUAGES` names them. */
export type Entry = readonly [en: string, de: string, vi: string];

const LANGUAGES: readonly Locale[] = ["en", "de", "vi"];

const WORDS = { ...SHARED, ...VIEWS, ...FORECAST } as const;

export type WordKey = keyof typeof WORDS;
type CountedKey = WordKey extends infer K
  ? K extends `${infer Base}.other`
    ? Base
    : never
  : never;

/**
 * hostLang picks the first language in the host browser's list that a view
 * ships, by primary subtag. "de-AT" reads German and "fr, vi" reads
 * Vietnamese. Anything else reads English.
 */
export function hostLang(): Locale {
  const preferred =
    navigator.languages.length > 0 ? navigator.languages : [navigator.language];
  for (const tag of preferred) {
    const primary = tag.split("-")[0]?.toLowerCase();
    const found = LANGUAGES.find((language) => language === primary);
    if (found !== undefined) return found;
  }
  return "en";
}

type Values = Readonly<Record<string, string | number>>;

function fill(text: string, values: Values): string {
  return text.replace(/\{(\w+)\}/g, (hole, name: string) =>
    name in values ? String(values[name]) : hole,
  );
}

function lookup(key: WordKey, values: Values): string {
  const entry: Entry = WORDS[key];
  return fill(entry[LANGUAGES.indexOf(hostLang())] ?? entry[0], values);
}

/** say is one phrase in the host's language, its `{holes}` filled. */
export function say(key: WordKey, values: Values = {}): string {
  return lookup(key, values);
}

/** sayCount is the phrase whose form follows the count: `{n}` is the count. */
export function sayCount(key: CountedKey, n: number, values: Values = {}) {
  const form = pluralCategory(hostLang(), n) === "one" ? "one" : "other";
  return lookup(`${key}.${form}`, { ...values, n });
}

/**
 * nounWord names a record kind in the host's language. A kind with no word
 * reads as its wire name in English and as "record" elsewhere.
 */
export function nounWord(noun: string): string {
  const key = `noun.${noun}`;
  if (key in WORDS) return lookup(key as WordKey, {});
  return hostLang() === "en" ? noun : say("noun.record");
}

/** inSentence lowers a label that continues a sentence, in the languages that do. */
export function inSentence(label: string): string {
  return hostLang() === "de" ? label : label.toLowerCase();
}
