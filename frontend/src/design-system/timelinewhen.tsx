import {
  activityDay,
  activityDayNearYear,
  activityTimeOfDay,
} from "../format/activitywhen";
import { type Locale, useLocale } from "../i18n";
import type { TimelineEntry } from "./timelineentry";

/**
 * TimelineWhen is the row's place on the axis: its time of day, one line in a
 * gutter the eye runs down. The day is the heading over the day's first row
 * (TimelineDay), and stays here for a screen reader, which hears each row
 * alone. Tabular digits keep the column straight.
 */
export function TimelineWhen({
  entry,
  zone,
}: Readonly<{ entry: TimelineMoment; zone: string }>) {
  const { locale } = useLocale();
  return (
    <span className="tl-when t-num">
      <span className="sr-only">{entryDay(entry, locale, zone)}</span>
      {entryTimeOfDay(entry, locale, zone)}
    </span>
  );
}

/**
 * TimelineDay is the quiet heading a day's rows sit under. It is hidden from a
 * screen reader, which already hears the day on every row, so the list's count
 * stays the count of what happened.
 */
export function TimelineDay({
  entry,
  zone,
  now,
}: Readonly<{ entry: TimelineMoment; zone: string; now: Date }>) {
  const { locale } = useLocale();
  return (
    <li className="tl-day" aria-hidden="true">
      <span className="tl-day-label t-num">
        {activityDayNearYear(
          entry.atIso,
          entry.atPrecision,
          locale,
          zone,
          now,
        )}
      </span>
    </li>
  );
}

/**
 * dayRepeats says, for each moment in a newest-first list, whether the one
 * above it fell on the same day.
 */
export function dayRepeats(
  moments: readonly (TimelineMoment | undefined)[],
  locale: Locale,
  zone: string,
): boolean[] {
  const days = moments.map((moment) =>
    moment ? entryDay(moment, locale, zone) : undefined,
  );
  return days.map(
    (day, index) => index > 0 && day !== undefined && day === days[index - 1],
  );
}

type TimelineMoment = Pick<TimelineEntry, "atIso" | "atPrecision">;

/** The date an entry falls on. */
export function entryDay(
  entry: TimelineMoment,
  locale: Locale,
  zone: string,
): string {
  return activityDay(entry.atIso, entry.atPrecision, locale, zone);
}

/** An entry's clock reading, or undefined when only its day is known. */
export function entryTimeOfDay(
  entry: TimelineMoment,
  locale: Locale,
  zone: string,
): string | undefined {
  return (
    activityTimeOfDay(entry.atIso, entry.atPrecision, locale, zone) ?? undefined
  );
}
