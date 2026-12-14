// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { isRealCalendarDay, shiftCalendarDay } from "../format/calendarday";
import { fiscalQuarter } from "./fiscalquarter";
import { problemFieldErrorsOf } from "./problem";

// The deals list's range dials, as the address and a saved view hold them.
//
// A saved view keeps each filter as one string. So a range is held as
// "low..high" with either end blank, and the wire's two bounds are read here.
// "this_quarter" stays a word rather than two days: a view saved on it still
// means the current quarter after the quarter turns.

/** The close-day dial: a "from..to" pair of days, or THIS_QUARTER. */
export const CLOSE_DAY_DIAL = "close_day";
/** The value dial: a "min..max" pair in minor units of the base currency. */
export const VALUE_DIAL = "value";
/** The probability dial: a "min..max" pair of whole percents, 0 to 100. */
export const WIN_PROBABILITY_DIAL = "win_probability";
export const THIS_QUARTER = "this_quarter";
/** The calendar month holding today, held as a word like THIS_QUARTER. */
export const THIS_MONTH = "this_month";
/** Every day before today: an open deal there is past its expected close. */
export const BEFORE_TODAY = "before_today";

const CLOSE_DAY_WORDS: ReadonlySet<string> = new Set([
  THIS_QUARTER,
  THIS_MONTH,
  BEFORE_TODAY,
]);

const RANGE_SEPARATOR = "..";

export type DayRange = Readonly<{ from?: string; to?: string }>;
export type MinorRange = Readonly<{ min?: number; max?: number }>;

/** Joins two ends into one dial value; "" when both are blank. */
export function encodeRange(low: string, high: string): string {
  return low || high ? `${low}${RANGE_SEPARATOR}${high}` : "";
}

function splitRange(value: string | undefined): [string, string] | undefined {
  const parts = value?.split(RANGE_SEPARATOR);
  if (parts?.length !== 2) return undefined;
  const [low = "", high = ""] = parts;
  return low || high ? [low, high] : undefined;
}

/** A "from..to" day range, or undefined for anything else. */
export function parseDayRange(value: string | undefined): DayRange | undefined {
  const ends = splitRange(value);
  if (!ends) return undefined;
  const [from, to] = ends;
  if ((from && !isRealCalendarDay(from)) || (to && !isRealCalendarDay(to))) {
    return undefined;
  }
  if (from && to && from > to) return undefined;
  return { from: from || undefined, to: to || undefined };
}

const MINOR = /^\d+$/;
const PERCENT = /^(100|[1-9]?\d)$/;

function parseNumberRange(
  value: string | undefined,
  end: RegExp,
): MinorRange | undefined {
  const ends = splitRange(value);
  if (!ends) return undefined;
  const [low, high] = ends;
  if ((low && !end.test(low)) || (high && !end.test(high))) {
    return undefined;
  }
  const min = low ? Number(low) : undefined;
  const max = high ? Number(high) : undefined;
  if (min !== undefined && max !== undefined && min > max) return undefined;
  return { min, max };
}

/** A "min..max" minor-unit range, or undefined for anything else. */
export function parseMinorRange(
  value: string | undefined,
): MinorRange | undefined {
  return parseNumberRange(value, MINOR);
}

/** A "min..max" range of whole percents, or undefined for anything else. */
export function parsePercentRange(
  value: string | undefined,
): MinorRange | undefined {
  return parseNumberRange(value, PERCENT);
}

/** The dial's value as a day range, with a word counted from `today`. */
export function closeDayRange(
  value: string | undefined,
  today: string,
  fiscalStartMonth: number,
): DayRange | undefined {
  switch (value) {
    case THIS_QUARTER:
      return fiscalQuarter(today, fiscalStartMonth);
    case THIS_MONTH:
      return calendarMonthOf(today);
    case BEFORE_TODAY:
      return { to: shiftCalendarDay(today, -1) };
    default:
      return parseDayRange(value);
  }
}

function calendarMonthOf(day: string): Readonly<{ from: string; to: string }> {
  const first = `${day.slice(0, 8)}01`;
  const nextFirst = shiftCalendarDay(first, 31).slice(0, 8);
  return { from: first, to: shiftCalendarDay(`${nextFirst}01`, -1) };
}

/** Whether a stored dial value is one the list can send. */
export function admitCloseDay(value: string | undefined) {
  return (value && CLOSE_DAY_WORDS.has(value)) || parseDayRange(value)
    ? value
    : undefined;
}

export function admitValueRange(value: string | undefined) {
  return parseMinorRange(value) ? value : undefined;
}

export function admitWinProbability(value: string | undefined) {
  return parsePercentRange(value) ? value : undefined;
}

export function admitCurrency(value: string | undefined) {
  return value && /^[A-Z]{3}$/.test(value) ? value : undefined;
}

export function admitCountry(value: string | undefined) {
  return value && /^[A-Z]{2}$/.test(value) ? value : undefined;
}

/**
 * The wire's bounds for the range dials. `closeDay` is the close-day dial
 * already read as days, since only the screen knows today and the fiscal year.
 */
export function rangeQueryParams(
  filters: Readonly<Record<string, string>>,
  closeDay: DayRange | undefined,
) {
  const value = parseMinorRange(filters[VALUE_DIAL]);
  const probability = parsePercentRange(filters[WIN_PROBABILITY_DIAL]);
  return {
    close_from: closeDay?.from,
    close_to: closeDay?.to,
    value_min: value?.min,
    value_max: value?.max,
    win_probability_min: probability?.min,
    win_probability_max: probability?.max,
    currency: admitCurrency(filters.currency),
    country: admitCountry(filters.country),
  };
}

/** What the reader's grants let a deal dial read, as the screen knows them. */
export type DialReach = Readonly<{
  baseCurrency: string | undefined;
  /** Whether a company can be searched for, which the company dial needs. */
  readsCompanies: boolean;
  /** The list filters `/me` says this reader's role is refused. */
  refused: readonly string[];
}>;

// The dials whose wire parameters carry another name: each range sends a pair
// of bounds. Every other dial is sent under its own key.
const DIAL_OF_PARAMETER: Readonly<Record<string, string>> = {
  close_from: CLOSE_DAY_DIAL,
  close_to: CLOSE_DAY_DIAL,
  value_min: VALUE_DIAL,
  value_max: VALUE_DIAL,
  win_probability_min: WIN_PROBABILITY_DIAL,
  win_probability_max: WIN_PROBABILITY_DIAL,
};

/** The dial that sends a deal list parameter. */
export function dialOfParameter(parameter: string): string {
  return DIAL_OF_PARAMETER[parameter] ?? parameter;
}

/**
 * The deal dials this reader's role refuses: the ones the server names, and the
 * company dial, which is picked by searching companies.
 */
export function roleRefusedDealDials(
  reach: Omit<DialReach, "baseCurrency">,
): ReadonlySet<string> {
  const refused = new Set(reach.refused.map(dialOfParameter));
  if (!reach.readsCompanies) refused.add("company_id");
  return refused;
}

/**
 * The deal dials this reader cannot narrow by: the role's, and the value while
 * no base currency is known to type it in.
 */
export function withheldDealDials(reach: DialReach): ReadonlySet<string> {
  const withheld = new Set(roleRefusedDealDials(reach));
  if (!reach.baseCurrency) withheld.add(VALUE_DIAL);
  return withheld;
}

/**
 * The dial a deal list request was refused because the reader's role masks
 * what it reads. Only a snapshot older than the role, or a server older than
 * this client, sends one.
 */
export function maskRefusedDialOf(error: unknown): string | undefined {
  const fault = problemFieldErrorsOf(error).find(
    (each) => each.code === "field_masked",
  );
  return fault && dialOfParameter(fault.field);
}

/**
 * The filters minus every withheld dial, so no dial narrows the list without a
 * chip to clear it. The same object comes back when nothing is dropped.
 */
export function withoutWithheldDials(
  filters: Readonly<Record<string, string>>,
  withheld: ReadonlySet<string>,
): Readonly<Record<string, string>> {
  if (!Object.keys(filters).some((key) => withheld.has(key))) return filters;
  return Object.fromEntries(
    Object.entries(filters).filter(([key]) => !withheld.has(key)),
  );
}

/** Whether any range dial narrows the list. */
export function narrowsByRange(filters: Readonly<Record<string, string>>) {
  return [CLOSE_DAY_DIAL, VALUE_DIAL, "currency", "country"].some((key) =>
    Boolean(filters[key]),
  );
}
