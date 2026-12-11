// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// How a record list writes a day and an amount: its table cells, its board
// cards and the board's stage bands. One module, so every list reads alike and
// `census/rules/list-format.census.ts` can hold the cells to it.

import type { Locale } from "../i18n";
import { formatMoney } from "./format";
import { formatDateAbbrev, formatDayMonthNearYear } from "./format.dates";
import { numberFormat } from "./formatters";
import { toMajorUnits } from "./minorunits";
import { formatMoneyOrWord, MONEY_ABSENT } from "./moneyword";

/** A day in a table cell, "11 Dec 2026". */
export function listDay(value: string, locale: Locale, zone: string): string {
  return formatDateAbbrev(value, locale, zone);
}

/** A day on a card, which drops the year inside `now`'s year: "17 Dec". */
export function listDayNear(
  value: string,
  locale: Locale,
  zone: string,
  now: Date,
): string {
  return formatDayMonthNearYear(value, locale, zone, now);
}

/**
 * An amount rounded to whole units, or the dash without one. Cents in a
 * column of figures are noise a reader scans past; the record keeps them. An
 * amount under one unit keeps its minor digits, so no amount reads as 0.
 */
export function listMoney(
  amountMinor: number | null | undefined,
  currency: string | null | undefined,
  locale: Locale,
): string {
  return formatMoneyOrWord(
    amountMinor,
    currency,
    locale,
    MONEY_ABSENT,
    (minor, code) => {
      const major = toMajorUnits(minor, code);
      if (major !== 0 && Math.abs(major) < 1) {
        return formatMoney(minor, code, locale);
      }
      return numberFormat(locale, {
        style: "currency",
        currency: code,
        minimumFractionDigits: 0,
        maximumFractionDigits: 0,
      }).format(major);
    },
  );
}
