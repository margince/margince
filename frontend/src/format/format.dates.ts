import type { components } from "../api/schema";
import type { Locale } from "../i18n";
import { calendarDay, middayInstant } from "./calendarday";
import { datePattern } from "./datepattern";
import { dateTimeFormat, zonelessDateTimeFormat } from "./formatters";
import {
  dateTimePreferences,
  FIXED_DATE_PATTERNS,
  formatPreferredDate,
  hourCycle,
} from "./preferences";
import { assertIanaZone, DAY_MS } from "./timezone";

export { assertIanaZone, isRenderableZone } from "./timezone";

/** A month number has no viewer timezone. UTC keeps Intl's scaffolding in the same month. */
export function monthName(
  month: number,
  locale: Locale,
  width: "long" | "short" | "narrow" = "long",
): string {
  return dateTimeFormat(locale, {
    month: width,
    timeZone: "UTC",
  }).format(new Date(Date.UTC(2026, month - 1, 1)));
}

/**
 * The month a calendar grid is showing, such as "August 2026".
 *
 * A month a reader is looking at, not a moment. The grid is built from local
 * dates, so this reads the local date back instead of pinning a zone. A
 * caller placing a UTC-dated moment names that zone.
 */
export function monthAndYear(
  month: Date,
  locale: Locale,
  zone?: string,
): string {
  const formatter =
    zone === undefined
      ? zonelessDateTimeFormat(locale, { month: "long", year: "numeric" })
      : dateTimeFormat(locale, {
          month: "long",
          year: "numeric",
          timeZone: zone,
        });
  return formatter.format(month);
}

/**
 * A weekday as the one or two letters a calendar's legend uses.
 *
 * From Intl rather than a list of our own. "S M T W T F S" is English, and a
 * hand-written row would sit unchanged over a German or Vietnamese month.
 */
export function weekdayInitial(day: Date, locale: Locale): string {
  return zonelessDateTimeFormat(locale, {
    weekday: "narrow",
  }).format(day);
}

/**
 * A calendar day written out in full, such as "Tuesday, 25 August 2026".
 *
 * The accessible name of a day in a grid. "25" alone names no month, and a
 * screen reader reaches the grid's heading several stops away.
 */
export function fullDayName(day: Date, locale: Locale): string {
  return zonelessDateTimeFormat(locale, {
    dateStyle: "full",
  }).format(day);
}

// Calendar dates are not UTC-midnight instants: their day survives every zone.
export function displayDay(value: string, zone: string): Date {
  return new Date(
    /^\d{4}-\d{2}-\d{2}$/.test(value) ? middayInstant(value, zone) : value,
  );
}

// Zone by purpose: personal deadlines localize to the user zone, and
// reporting-period labels bucket on the workspace zone. The caller picks the
// purpose; this helper only attaches the zone.
export function formatDate(
  utcIso: string,
  locale: Locale,
  zone: string,
): string {
  assertIanaZone(zone);
  const formatter = dateTimeFormat(locale, {
    timeZone: zone,
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
  });
  return formatPreferredDate(formatter, displayDay(utcIso, zone));
}

/**
 * The day as a page names it over a greeting: the weekday, the day and the
 * month written out, as in "Thursday, 4 September". Intl's own names in the
 * reader's locale, so de and vi read correctly with no lookup table of ours.
 * Zone-by-purpose as everywhere here: the day a reader is in, so it takes
 * the viewer's zone, never the workspace's. A line too narrow for the whole
 * name takes the `short` weekday.
 */
export function formatDayLong(
  utcIso: string,
  locale: Locale,
  zone: string,
  weekday: "long" | "short" = "long",
): string {
  assertIanaZone(zone);
  return dateTimeFormat(locale, {
    timeZone: zone,
    weekday,
    day: "numeric",
    month: "long",
  }).format(displayDay(utcIso, zone));
}

// A date a reader scans rather than keys into a form: a record's header meta
// line, never a table column copied into a spreadsheet.
// The abbreviated month (Intl's locale name, so de and vi read correctly) sets
// it apart from `formatDate`, the numeric, sortable form.
export function formatDateAbbrev(
  utcIso: string,
  locale: Locale,
  zone: string,
): string {
  if (dateTimePreferences().dateFormat !== "locale")
    return formatDate(utcIso, locale, zone);
  assertIanaZone(zone);
  return dateTimeFormat(locale, {
    timeZone: zone,
    day: "numeric",
    month: "short",
    year: "numeric",
  }).format(displayDay(utcIso, zone));
}

/**
 * A date known only to its month, as "Mar 2021": `formatDateAbbrev` without
 * the day. It names a calendar month, not a moment, so no zone moves it. A
 * fixed date format writes the month and year in that format's order.
 */
export function formatMonthAbbrev(day: string, locale: Locale): string {
  const year = day.slice(0, 4);
  const month = day.slice(5, 7);
  const format = dateTimePreferences().dateFormat;
  if (format !== "locale") {
    const { order, separator } = datePattern(locale, format);
    return order
      .filter((part) => part !== "day")
      .map((part) => (part === "year" ? year : month))
      .join(separator);
  }
  return dateTimeFormat(locale, {
    month: "short",
    year: "numeric",
    timeZone: "UTC",
  }).format(new Date(Date.UTC(Number(year), Number(month) - 1, 1)));
}

/**
 * Two dates as one span that names their shared month and year once, as
 * "1–6 Nov 2026" or "1 Oct – 31 Dec 2026", in each locale's own range form.
 */
export function formatDateAbbrevRange(
  fromIso: string,
  toIso: string,
  locale: Locale,
  zone: string,
): string {
  if (dateTimePreferences().dateFormat !== "locale")
    return `${formatDate(fromIso, locale, zone)} – ${formatDate(toIso, locale, zone)}`;
  assertIanaZone(zone);
  return dateTimeFormat(locale, {
    timeZone: zone,
    day: "numeric",
    month: "short",
    year: "numeric",
  }).formatRange(displayDay(fromIso, zone), displayDay(toIso, zone));
}

/**
 * A run of calendar days as one span, "29 June – 5 July". Intl's own range
 * form, so each locale joins and shortens the two ends its own way.
 */
export function formatDayRange(
  from: string,
  to: string,
  locale: Locale,
  zone: string,
): string {
  assertIanaZone(zone);
  return dateTimeFormat(locale, {
    timeZone: zone,
    day: "numeric",
    month: "long",
  }).formatRange(displayDay(from, zone), displayDay(to, zone));
}

/**
 * A day and month for dates whose surrounding period already supplies the year.
 * A fixed installation format writes it in that format's order without the
 * year ("23.10"), so it reads like every full date beside it.
 */
export function formatDayMonth(
  utcIso: string,
  locale: Locale,
  zone: string,
): string {
  assertIanaZone(zone);
  const format = dateTimePreferences().dateFormat;
  if (format !== "locale") {
    const parts = dateTimeFormat(locale, {
      timeZone: zone,
      day: "2-digit",
      month: "2-digit",
    }).formatToParts(displayDay(utcIso, zone));
    const { order, separator } = FIXED_DATE_PATTERNS[format];
    return order
      .filter((part) => part !== "year")
      .map((type) => parts.find((part) => part.type === type)?.value ?? "")
      .join(separator);
  }
  return dateTimeFormat(locale, {
    timeZone: zone,
    day: "numeric",
    month: "short",
  }).format(displayDay(utcIso, zone));
}

// Not `formatDayMonth` on a card: a bare "4 Mar" is ambiguous once the date is
// outside `now`'s year. `now` is the caller's, so the formatter stays pure.
// `weekday` puts the short weekday first, in the order each locale writes it.
// A fixed numeric date format has no short form, so it always writes the year.
export function formatDayMonthNearYear(
  utcIso: string,
  locale: Locale,
  zone: string,
  now: Date,
  weekday = false,
): string {
  if (dateTimePreferences().dateFormat !== "locale")
    return formatDate(utcIso, locale, zone);
  assertIanaZone(zone);
  const day = displayDay(utcIso, zone);
  const yearIn = (at: Date) => calendarDay(at, zone).slice(0, 4);
  return dateTimeFormat(locale, {
    timeZone: zone,
    ...(weekday ? { weekday: "short" } : {}),
    day: "numeric",
    month: "short",
    ...(yearIn(day) === yearIn(now) ? {} : { year: "numeric" }),
  }).format(day);
}

/**
 * The wall-clock time of an instant, with no date, as in "09:05".
 *
 * For a row whose date is already printed beside it, where repeating the date
 * per line is noise. One caller today: it lives here because this module is
 * where a locale reaches a formatter, not because a second caller is expected.
 * A private copy in the screen would be a second locale decision, which is the
 * thing this module exists to prevent.
 */
export function formatTimeOfDay(
  utcIso: string,
  locale: Locale,
  zone: string,
): string {
  assertIanaZone(zone);
  return dateTimeFormat(locale, {
    timeZone: zone,
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: hourCycle(),
  }).format(new Date(utcIso));
}

/** An instant inside the past week as its weekday and time, as in "Mon 16:40". */
export function formatWeekdayTime(
  utcIso: string,
  locale: Locale,
  zone: string,
): string {
  assertIanaZone(zone);
  return dateTimeFormat(locale, {
    timeZone: zone,
    weekday: "short",
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: hourCycle(),
  }).format(new Date(utcIso));
}

/** The hour alone, as a clock face's mark: "09", or "09 AM" on a 12-hour clock. */
export function formatHourOfDay(
  utcIso: string,
  locale: Locale,
  zone: string,
): string {
  assertIanaZone(zone);
  // A locale's own word for "o'clock" is dropped; the day period is kept.
  return dateTimeFormat(locale, {
    timeZone: zone,
    hour: "2-digit",
    hourCycle: hourCycle(),
  })
    .formatToParts(new Date(utcIso))
    .filter((part) => part.type === "hour" || part.type === "dayPeriod")
    .map((part) => part.value)
    .join(" ");
}

/**
 * A wall-clock hour as a clock face's mark, for a scale drawn in the reader's
 * own hours. It is no instant, so no summer time gap can move or refuse it.
 */
export function formatWallHour(hour: number, locale: Locale): string {
  const instant = new Date(Date.UTC(2000, 0, 1, hour % 24)).toISOString();
  return formatHourOfDay(instant, locale, "UTC");
}

export function formatDateTime(
  utcIso: string,
  locale: Locale,
  zone: string,
): string {
  assertIanaZone(zone);
  if (dateTimePreferences().dateFormat !== "locale") {
    return `${formatDate(utcIso, locale, zone)}, ${formatTimeOfDay(utcIso, locale, zone)}`;
  }
  return dateTimeFormat(locale, {
    timeZone: zone,
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: hourCycle(),
  }).format(new Date(utcIso));
}

/**
 * An instant as a record page writes it: `formatDateAbbrev` with the time
 * after it, as "16 Nov 2026, 13:49", so a dated row reads like the page's
 * other dates. A fixed date format writes `formatDateTime`'s numeric form.
 */
export function formatDateTimeAbbrev(
  utcIso: string,
  locale: Locale,
  zone: string,
): string {
  assertIanaZone(zone);
  if (dateTimePreferences().dateFormat !== "locale") {
    return formatDateTime(utcIso, locale, zone);
  }
  return dateTimeFormat(locale, {
    timeZone: zone,
    day: "numeric",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: hourCycle(),
  }).format(new Date(utcIso));
}

/**
 * calendarDaysBetween counts whole days between two instants by the calendar of
 * a named zone. It is the frontend spelling of the backend's
 * shared/kernel/elapsed.Days. The zone is required so a caller cannot count in
 * another calendar than the one its date is drawn in.
 *
 * Not by elapsed milliseconds: calendar days and a duration divided by 24 hours
 * agree only around midnight. The server counts calendar days. A screen
 * counting the other way would print two numbers for one silence.
 *
 * Each instant is named with `calendarDay`. The two names are read as UTC
 * midnights, a whole number of days apart even across a DST change.
 *
 * Held by two tests. format.calendar-days.test.ts pins the boundary cases:
 * 23:00 to 01:00 is one day, not zero, and the zone moves the answer.
 * census/rules/calendar-days-zone.census.ts fails a caller that names no zone.
 */
export function calendarDaysBetween(
  from: Date,
  to: Date,
  zone: string,
): number {
  const midnightOfNamedDay = (at: Date) =>
    Date.parse(`${calendarDay(at, zone)}T00:00:00Z`);
  return (midnightOfNamedDay(to) - midnightOfNamedDay(from)) / DAY_MS;
}

/**
 * The clock hour, 0-23, that an instant reads as in one zone.
 *
 * The hour carries no locale (08 is 08 in every language). So the locale is
 * `en` for an unambiguous `hourCycle: "h23"`, and the zone is what the caller asks.
 *
 * Used to decide which greeting a reader gets, which is a fact about their
 * morning rather than about any record.
 */
export function hourInZone(instant: Date, zone: string): number {
  const hour = dateTimeFormat("en", {
    hour: "numeric",
    hourCycle: "h23",
    timeZone: zone,
  }).format(instant);
  return Number.parseInt(hour, 10);
}

/**
 * A task's due date, with its time of day when the task has one
 * (`due_has_time`). A read that does not carry the flag passes nothing and
 * gets the date alone.
 */
export function formatDue(
  dueAt: string,
  hasTime: boolean | undefined,
  locale: Locale,
  zone: string,
  intent?: components["schemas"]["IntentTime"],
): string {
  const clock = dueDisplayClock(dueAt, zone, intent);
  const shown =
    hasTime === true
      ? formatDateTime(clock.at, locale, clock.zone)
      : formatDate(clock.at, locale, clock.zone);
  return shown + clock.suffix;
}

/**
 * formatDue in the day-and-month form a row or a chip has room for. Given
 * `now`, a day outside its year names the year, as formatDayMonthNearYear does.
 */
export function formatDueCompact(
  dueAt: string,
  hasTime: boolean | undefined,
  locale: Locale,
  zone: string,
  intent?: components["schemas"]["IntentTime"],
  now?: Date,
): string {
  const clock = dueDisplayClock(dueAt, zone, intent);
  // A chosen clock prints on UTC, so `now` moves to the reader's own day there.
  const readerNow =
    now && clock.zone !== zone
      ? new Date(`${calendarDay(now, zone)}T12:00:00Z`)
      : now;
  const day = readerNow
    ? formatDayMonthNearYear(clock.at, locale, clock.zone, readerNow)
    : formatDayMonth(clock.at, locale, clock.zone);
  const shown =
    hasTime === true
      ? `${day}, ${formatTimeOfDay(clock.at, locale, clock.zone)}`
      : day;
  return shown + clock.suffix;
}

/**
 * The clock a time was agreed on, named by its zone, to stand beside the
 * reader's own reading of that instant. Its day shows only where it is not the
 * reader's day.
 */
export function formatAgreedClock(
  at: string,
  intent: components["schemas"]["IntentTime"],
  locale: Locale,
  zone: string,
): string {
  const clock = dueDisplayClock(at, zone, intent);
  const time = formatTimeOfDay(clock.at, locale, clock.zone);
  const sameDay =
    intent.wall_clock.slice(0, 10) === calendarDay(new Date(at), zone);
  const shown = sameDay
    ? time
    : `${formatDayMonth(clock.at, locale, clock.zone)}, ${time}`;
  return `${shown} ${intent.timezone}`;
}

function dueDisplayClock(
  dueAt: string,
  zone: string,
  intent?: components["schemas"]["IntentTime"],
) {
  if (!intent) return { at: dueAt, zone, suffix: "" };
  return {
    // UTC lets Intl print the chosen clock without resolving it as an instant.
    at: `${intent.wall_clock}Z`,
    zone: "UTC",
    suffix: intent.timezone === zone ? "" : ` (${intent.timezone})`,
  };
}
