import { type Locale, translate } from "../i18n";
import type { AgeParts } from "./format";
import { relativeTimeFormat } from "./formatters";

/**
 * An instant as an offset from `now` in the largest whole unit, in the reader's
 * language ("3 hours ago", "in 12 minutes"). For a status that is read against
 * the clock, where an absolute time makes the reader do the subtraction.
 */
export function formatRelativeTime(
  at: string,
  locale: Locale,
  now: Date = new Date(),
): string {
  const delta = new Date(at).getTime() - now.getTime();
  if (locale === "vi" && delta <= 0 && delta > -60_000) {
    return translate(locale, "elapsed.justNow");
  }
  const seconds = Math.round(delta / 1000);
  const abs = Math.abs(seconds);
  const [unit, size] =
    abs >= 86_400
      ? (["day", 86_400] as const)
      : abs >= 3_600
        ? (["hour", 3_600] as const)
        : (["minute", 60] as const);
  return relativeTimeFormat(locale, {
    numeric: "auto",
  }).format(Math.trunc(seconds / size), unit);
}

// Always a number: the words "yesterday" and "today" are the caller's, since
// some languages capitalize them ("Hôm qua") and they sit inside a sentence.
const COUNTED = { numeric: "always" } as const;

/** An age as a time before now: "3 days ago", "5 hours ago". */
export function formatAgeAgo(age: AgeParts, locale: Locale): string {
  return relativeTimeFormat(locale, COUNTED).format(-age.count, age.unit);
}

/** A span still to run as a time from now: "in 3 hours". */
export function formatAgeAhead(age: AgeParts, locale: Locale): string {
  return relativeTimeFormat(locale, COUNTED).format(age.count, age.unit);
}
