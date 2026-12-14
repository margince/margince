// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { de } from "../src/i18n/de";
import { en } from "../src/i18n/en";
import type { HomeWalkWords } from "./homewalk";

/**
 * The words of the Home walk in both languages, read from the catalogs the
 * screen itself reads. A step names a catalog key and never spells a label, so
 * a renamed label cannot leave one language behind.
 */
export const homeLocales = ["en", "de"] as const;
export type HomeLocale = (typeof homeLocales)[number];

type Key = keyof typeof en;

const catalogs: Record<HomeLocale, Readonly<Record<Key, string>>> = { en, de };

const literal = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

/** One catalog entry with its placeholders filled. */
export function say(
  locale: HomeLocale,
  key: Key,
  values: Readonly<Record<string, string | number>> = {},
): string {
  return catalogs[locale][key].replace(/\{([a-z]+)\}/gi, (_, name: string) =>
    String(values[name] ?? `{${name}}`),
  );
}

/** The browser language that goes with each walk language. */
export const browserLocale: Record<HomeLocale, string> = {
  en: "en-US",
  de: "de-DE",
};

/**
 * A catalog entry as a pattern for a name that starts with it. A value that
 * ends in * stands for any text after it, so a first name matches a full one.
 */
export function sayStart(
  locale: HomeLocale,
  key: Key,
  values: Readonly<Record<string, string>>,
): RegExp {
  const parts = catalogs[locale][key]
    .split(/(\{[a-z]+\})/i)
    .map((part) => {
      const name = /^\{([a-z]+)\}$/i.exec(part)?.[1];
      if (name === undefined) return literal(part);
      if (!(name in values)) return ".*";
      const given = values[name];
      return given.endsWith("*")
        ? `${literal(given.slice(0, -1))}.*`
        : literal(given);
    })
    .join("");
  return new RegExp(`^${parts}`);
}

/** What the shared walk steps read, in the run's language. */
export function walkWords(locale: HomeLocale): HomeWalkWords {
  return {
    states: {
      all: say(locale, "home.deals.all"),
      actNow: say(locale, "home.state.act_now"),
      suggested: say(locale, "home.state.suggested"),
      review: say(locale, "home.state.review"),
      scheduled: say(locale, "home.state.scheduled"),
      waiting: say(locale, "home.state.waiting"),
    },
    dealsMeta:
      locale === "en"
        ? /^7 open( deals)? · €662,000(\.00)?$/
        : /^7 offene Deals · (€\s?662[.,]000([.,]00)?|662[.,]000([.,]00)?\s?€)$/,
    call: (firstName) =>
      sayStart(locale, "home.action.call", { name: `${firstName}*` }),
    workThrough: new RegExp(
      `^${literal(say(locale, "home.workThrough_other", { count: "#" })).replace("#", "\\d+")}$`,
    ),
  };
}
