// The words an embedded view shows, read from the app
// catalogs (`copy.ts`). A view takes its language from the host
// browser and carries no other part of the catalogs.

import { pluralCategory } from "../format/plural";
import type { Locale } from "../i18n/locale";
import { MCP_APP_COPY, type McpAppKey } from "./copy";

const LANGUAGES: readonly Locale[] = ["en", "de", "vi"];

export type WordKey = McpAppKey;
type CountedKey = WordKey extends infer K
  ? K extends `${infer Base}_other`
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
  return fill(MCP_APP_COPY[hostLang()][key], values);
}

/** say is one phrase in the host's language, its `{holes}` filled. */
export function say(key: WordKey, values: Values = {}): string {
  return lookup(key, values);
}

/** sayCount is the phrase whose form follows the count: `{count}` is the count. */
export function sayCount(key: CountedKey, count: number, values: Values = {}) {
  const form = pluralCategory(hostLang(), count) === "one" ? "one" : "other";
  return lookup(`${key}_${form}`, { ...values, count });
}

/**
 * nounWord names a record kind in the host's language. A kind with no word
 * reads as its wire name in English and as "record" elsewhere.
 */
export function nounWord(noun: string): string {
  const key = `mcpApps.noun.${noun}`;
  if (key in MCP_APP_COPY.en) return lookup(key as WordKey, {});
  return hostLang() === "en" ? noun : say("mcpApps.noun.record");
}

/** inSentence lowers a label that continues a sentence, in the languages that do. */
export function inSentence(label: string): string {
  return hostLang() === "de" ? label : label.toLowerCase();
}
