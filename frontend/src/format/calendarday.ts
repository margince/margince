// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Calendar days, as the reader keeps them. Two halves of ONE contract: the day
// a reader picks in a form, and the day a screen files an instant under. They
// agree only while both are read in the same zone, which is why they are spelled
// here together instead of once per screen — the tasks list grouped by UTC
// calendar day while the form minted its instant from local wall time, and every
// reader west of UTC watched a task they had just filed for today appear under
// Upcoming.
//
// All but `today` are pure and take their zone (or the reader's own wall clock)
// as input, so nothing here has to be tested against the machine's own zone.

import type { components } from "../api/schema";
import { type ISODate, isISODate } from "./datepattern";
import { pinnedDateTimeFormat } from "./formatters";
import {
  DAY_MS,
  endOfDayInZone,
  instantAtWallClock,
  wallClockTime,
} from "./timezone";

// The calendar day an instant falls on, in a named IANA zone, as `yyyy-mm-dd` so
// two of them compare as strings without a second parse.
//
// Assembled from the parts rather than from a locale whose short date happens to
// come out ISO-ordered. What the parts guarantee is the ORDER and the padding,
// which is the whole reason this string is comparable — a locale's date format is
// data, it varies with the runtime's ICU, and a bucketing rule that reads
// "yesterday" because a format changed under it would be invisible.
function dayFormatter(zone: string): Intl.DateTimeFormat {
  return pinnedDateTimeFormat("en-CA", {
    timeZone: zone,
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  });
}

/**
 * Whether a `YYYY-MM-DD` string names a day that EXISTS.
 *
 * A shape test is not enough: `2026-02-30` and `2026-13-01` are both spelled
 * correctly and neither is a date. This compares the parts against what a real
 * calendar holds — which needs no clock and no zone at all, because the
 * question is about the STRING, not about whose calendar it lands on.
 *
 * It lives beside calendarDay because it is the same subject: what a calendar
 * day is, and which strings are one.
 */
export function isRealCalendarDay(day: string): boolean {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(day);
  if (!match) {
    return false;
  }
  const [year, month, dayOfMonth] = match.slice(1).map(Number);
  if (year === undefined || month === undefined || dayOfMonth === undefined) {
    return false;
  }
  return (
    month >= 1 &&
    month <= 12 &&
    dayOfMonth >= 1 &&
    dayOfMonth <= daysIn(year, month)
  );
}

// How many days a month holds, February following the Gregorian leap rule
// (every four years, except centuries, except every four hundred).
function daysIn(year: number, month: number): number {
  if (month === 2) {
    const leap = (year % 4 === 0 && year % 100 !== 0) || year % 400 === 0;
    return leap ? 29 : 28;
  }
  return [4, 6, 9, 11].includes(month) ? 30 : 31;
}

export function calendarDay(at: Date, zone: string): ISODate {
  const parts = new Map(
    dayFormatter(zone)
      .formatToParts(at)
      .map((part) => [part.type, part.value]),
  );
  const [year, month, day] = [
    parts.get("year"),
    parts.get("month"),
    parts.get("day"),
  ];
  if (!year || !month || !day) {
    // Unreachable for the options above, and worth refusing rather than
    // returning "undefined-undefined-undefined", which would compare equal to
    // itself and quietly bucket every task into one day.
    throw new Error(`no calendar day for zone ${zone}`);
  }
  const result = `${year.padStart(4, "0")}-${month}-${day}`;
  if (!isISODate(result))
    throw new RangeError(`invalid calendar day for zone ${zone}`);
  return result;
}

// Whether two instants share a day on `zone`'s wall clock. Asked in the zone
// the row is drawn in, never the runner's: a meeting at 23:30 in Berlin, read
// on a machine set to UTC, is still tonight's meeting to the reader.
export function sameCalendarDay(a: Date, b: Date, zone: string): boolean {
  return calendarDay(a, zone) === calendarDay(b, zone);
}

export function shiftCalendarDay(day: string, days: number): ISODate {
  if (!isRealCalendarDay(day))
    throw new RangeError(`not a calendar day: ${day}`);
  const carrier = new Date(`${day}T12:00:00Z`);
  carrier.setUTCDate(carrier.getUTCDate() + days);
  const shifted = carrier.toISOString().slice(0, 10);
  if (!isISODate(shifted)) throw new RangeError(`no calendar day ${shifted}`);
  return shifted;
}

// The last day of the month `months` after `day`'s own: 0 is its own month.
// It is the day before the first of the month after that one.
export function monthEndAfter(day: string, months: number): ISODate {
  if (!isRealCalendarDay(day))
    throw new RangeError(`not a calendar day: ${day}`);
  const index = Number(day.slice(0, 4)) * 12 + Number(day.slice(5, 7)) + months;
  const year = Math.floor(index / 12);
  const month = String((index % 12) + 1).padStart(2, "0");
  return shiftCalendarDay(`${year}-${month}-01`, -1);
}

// The day it is now in `zone`, for a form whose date box opens on it and
// refuses anything earlier. The zone is the one the form's server counts its
// days in, so the floor the form offers is a day the server takes.
export function todayIn(zone: string): string {
  return calendarDay(new Date(), zone);
}

// The days a task's due date may fall on: one day inside the server's window
// of ten years back and ten ahead. A day the box accepts is then never one
// the server refuses at that day's clock time.
export const DUE_YEARS_BACK = 10;
export const DUE_YEARS_AHEAD = 10;

export function dueDayBounds(zone: string): { min: ISODate; max: ISODate } {
  const today = todayIn(zone);
  // Year arithmetic on the day itself. A 29 February with no twin rolls on to
  // 1 March, as the server's time.AddDate does.
  const yearsFrom = (years: number, nudge: number) => {
    const day = `${Number(today.slice(0, 4)) + years}${today.slice(4)}`;
    const real = isRealCalendarDay(day) ? day : `${day.slice(0, 5)}03-01`;
    return shiftCalendarDay(real, nudge);
  };
  return {
    min: yearsFrom(-DUE_YEARS_BACK, 1),
    max: yearsFrom(DUE_YEARS_AHEAD, -1),
  };
}

// The calendar MONTH an instant falls in, in a named IANA zone, as `yyyy-mm`.
//
// Derived from calendarDay rather than assembled again, so the two granularities
// cannot answer about different months. It exists because the day rule was
// spelled at month granularity by hand — `new Date().toISOString().slice(0, 7)`
// — and a census looking for the day-length slice could not see it: in the
// first hours of a new month east of UTC, where the reader has turned the page
// and UTC has not, that answers about UTC's month rather than the one on their
// calendar, and a usage page opens on a month they are no longer in.
export function calendarMonth(at: Date, zone: string): string {
  return calendarDay(at, zone).slice(0, "yyyy-mm".length);
}

// The wire instant for a due date somebody picked as a calendar day — the
// `yyyy-mm-dd` a date input yields, which every caller has already checked is
// non-empty.
//
// The day ends on the clock of the user who picks it (decision A1 on
// #7894): a day picked in Berlin ends at midnight in Berlin, and a colleague
// elsewhere sees that same moment in their own zone. Callers pass the zone from
// `useViewerZone()`, the zone the picker reads the day in. Tasks minted before
// this ended on the installation's clock and keep that moment.
//
// `endOfDayInZone` already resolves a named day's end against a zone's real
// offset, DST included, and privacy files its deadlines with it. Reuse rather
// than a second algorithm: it returns the day's last millisecond, so this floors
// to the whole second the task writer has always sent.
//
// With a callback time (`HH:MM`), the task is due at that wall-clock time in
// `zone`, by instantAtWallClock's DST rule, to the whole second.
export function dueInstant(day: string, zone: string, time = ""): string {
  // Refused explicitly, because the arithmetic below no longer refuses it on
  // its own. `new Date("10000-09-15T23:59:59")` threw a RangeError, and that
  // throw was the only thing standing between a year typo and a due date ten
  // thousand years out; a zone-resolved instant accepts the same string
  // happily. HTML permits a year of four OR MORE digits, so this is a value a
  // real date box reports — `taskduedate.guard.test.ts` measures it.
  if (!isRealCalendarDay(day)) {
    throw new RangeError(`not a calendar day: ${day}`);
  }
  // Years 0-99 are refused rather than resolved. `endOfDayInZone` reaches
  // Date.UTC, which maps a two-digit year onto 1900-1999 — so "0099-09-09"
  // would come back as 1999 and the caller would never know the day it asked
  // for was not the day it got. isRealCalendarDay admits it on shape, and this
  // is the one place that can tell the difference.
  if (Number(day.slice(0, 4)) < 100) {
    throw new RangeError(`year out of range: ${day}`);
  }
  // FLOORED, not truncated toward zero. `% 1000` on a negative instant rounds
  // the wrong way — a day before 1970 would land on the next day's midnight,
  // which is the very off-by-one-day this signature exists to end.
  if (time !== "") {
    const match = /^([01]\d|2[0-3]):([0-5]\d)$/.exec(time);
    if (!match) {
      throw new RangeError(`not a time of day: ${time}`);
    }
    const ms = (Number(match[1]) * 60 + Number(match[2])) * 60_000;
    return new Date(instantAtWallClock(day, ms, zone)).toISOString();
  }
  const lastMs = new Date(endOfDayInZone(day, zone)).getTime();
  return new Date(Math.floor(lastMs / 1000) * 1000).toISOString();
}

// Local controls need the chosen zone when reopening a saved local-time intent.
export function localDateTimeValue(utcIso: string, zone: string): string {
  const at = new Date(utcIso);
  return `${calendarDay(at, zone)}T${wallClockTime(at.getTime(), zone)}`;
}

/** The day a `Date` falls on in the reader's own zone, as `YYYY-MM-DD`. */
export function isoDay(at: Date): ISODate {
  const pad = (value: number, width = 2) => String(value).padStart(width, "0");
  return `${pad(at.getFullYear(), 4)}-${pad(at.getMonth() + 1)}-${pad(at.getDate())}` as ISODate;
}

// The instant that is NOON of a picked calendar day in a named zone — for a
// backdated entry whose screens render dates in that zone (the record pages'
// own record zone): filing it at the zone's own midday is what keeps it on the
// picked day both there and in the wall clock of any writer within twelve
// hours of that zone.
//
// It renders, so it never throws. An unreal day or a year below 100, which
// instantAtWallClock refuses, rolls over the way JavaScript parses it instead.
export function middayInstant(day: string, zone: string): string {
  try {
    return new Date(instantAtWallClock(day, DAY_MS / 2, zone)).toISOString();
  } catch (error) {
    if (!(error instanceof RangeError)) throw error;
    const rolled = new Date(`${day}T12:00:00Z`);
    return Number.isNaN(rolled.getTime()) ? day : rolled.toISOString();
  }
}

/**
 * The ISO 8601 week number of a `yyyy-mm-dd` day. A week runs Monday to
 * Sunday, and week 1 is the one holding the year's first Thursday.
 */
export function isoWeekOf(day: string): number {
  const thursday = (at: number) =>
    at + (3 - ((new Date(at).getUTCDay() + 6) % 7)) * DAY_MS;
  const own = thursday(
    Date.UTC(
      Number(day.slice(0, 4)),
      Number(day.slice(5, 7)) - 1,
      Number(day.slice(8, 10)),
    ),
  );
  const first = thursday(Date.UTC(new Date(own).getUTCFullYear(), 0, 4));
  return 1 + Math.round((own - first) / (7 * DAY_MS));
}

/** The ISO 8601 week number of the week before the one holding `day`. */
export function isoWeekBefore(day: string): number {
  const before = new Date(Date.parse(`${day}T00:00:00Z`) - 7 * DAY_MS);
  const pad = (value: number) => String(value).padStart(2, "0");
  return isoWeekOf(
    `${before.getUTCFullYear()}-${pad(before.getUTCMonth() + 1)}-${pad(before.getUTCDate())}`,
  );
}

/**
 * The zone whose calendar counts a task's due day. A task with only a date
 * reads on the company's, the calendar the Worklist groups it by, so every page
 * calls it overdue together. A task with a time, or one a read does not say,
 * reads on the reader's own clock.
 */
export function taskDueZone(
  hasTime: boolean | undefined,
  readerZone: string,
  companyZone: string,
): string {
  return hasTime === false ? companyZone : readerZone;
}

/**
 * The instant to read a task's due day from, in `zone`. A task with a date and
 * no time is due on the date its chosen clock names. It returns that day's end
 * in `zone`, so every reader prints and counts the chosen date. A timed task,
 * or one with no chosen clock, keeps its own instant.
 *
 * Mirrors the backend's deadline.WallDayOffset; both tests read
 * deadline/testdata/pickedday.json.
 */
export function taskDueOnDay(
  dueAt: string,
  hasTime: boolean | undefined,
  intent: components["schemas"]["IntentTime"] | null | undefined,
  zone: string,
): string {
  if (hasTime === true || !intent) return dueAt;
  const day = intent.wall_clock.slice(0, 10);
  return isRealCalendarDay(day) ? dueInstant(day, zone) : dueAt;
}
