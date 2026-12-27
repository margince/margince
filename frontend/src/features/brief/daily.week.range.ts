// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { activityDate } from "../../format/activitywhen";
import { shiftCalendarDay } from "../../format/calendarday";
import type { ISODate } from "../../format/datepattern";
import { startOfDayInZone } from "../../format/timezone";
import { type Translator, useT } from "../../i18n";
import { unwrap } from "../../lib/problem";
import { useViewerId } from "../../lib/session";

type Activity = components["schemas"]["Activity"];
type Precision = components["schemas"]["OccurredPrecision"];
type Diary = components["schemas"]["ReaderCalendar"];

/** Working days the strip shows before and after today. */
const BACK = 2;
const AHEAD = 4;
/** Above this many the server's page is cut, and the days it cut are unread. */
const RANGE_LIMIT = 200;

export type CalendarMeeting = Readonly<{
  id: string;
  at: string;
  precision: Precision;
  title: string;
  minutes: number | null;
}>;

/** A day on the strip; `meetings` is null when the day was not read. */
export type CalendarDay = Readonly<{
  day: ISODate;
  meetings: readonly CalendarMeeting[] | null;
}>;

const weekend = (day: ISODate) => {
  const weekday = new Date(`${day}T12:00:00Z`).getUTCDay();
  return weekday === 0 || weekday === 6;
};

function workdayFrom(day: ISODate, steps: number): ISODate {
  let at = day;
  for (let left = Math.abs(steps); left > 0; ) {
    at = shiftCalendarDay(at, Math.sign(steps));
    if (!weekend(at)) left -= 1;
  }
  return at;
}

/** The first and last day the one range read covers. */
export function calendarSpan(today: ISODate) {
  return { first: workdayFrom(today, -BACK), last: workdayFrom(today, AHEAD) };
}

export const startOf = (meeting: CalendarMeeting) =>
  meeting.precision === "day"
    ? Number.POSITIVE_INFINITY
    : Date.parse(meeting.at);

type RangeRead = Readonly<{
  meetings: readonly CalendarMeeting[];
  /** Where a cut page stopped reading, as epoch ms; absent when nothing was cut. */
  cutAt: number | undefined;
  /** Whether the reader's own calendar feeds the list; absent when unknown. */
  diary: Diary | undefined;
  /** The last refresh failed, so these meetings are the last good read. */
  stale: boolean;
}>;

/** The first instant after a day, for a timed meeting in the zone and for a
 *  dated one, which is stored on its UTC day. */
const dayEnd = (day: ISODate, zone: string) =>
  Math.max(
    Date.parse(startOfDayInZone(day, zone, 1)),
    Date.parse(`${shiftCalendarDay(day, 1)}T00:00:00Z`),
  );

/** The meetings the range read holds for a day, or null for a day it did not
 *  reach: a cut page counts only the days that end before where it stopped.
 *  With no calendar feeding the list, a day without meetings is unknown, not free.
 *  `partly` keeps what was read of a cut day, for a page that says it was cut. */
function rangeLookup(range: RangeRead, zone: string, partly = false) {
  const byDay = new Map<string, CalendarMeeting[]>();
  for (const meeting of range.meetings) {
    const day = activityDate(meeting.at, meeting.precision, zone);
    byDay.set(day, [...(byDay.get(day) ?? []), meeting]);
  }
  const none = range.diary === "connected" ? [] : null;
  const { cutAt } = range;
  return (day: ISODate): CalendarMeeting[] | null =>
    cutAt !== undefined && dayEnd(day, zone) > cutAt
      ? (partly && byDay.get(day)) || null
      : (byDay.get(day) ?? none);
}

function todayOf(
  range: readonly CalendarMeeting[] | null,
  home: readonly CalendarMeeting[] | undefined,
): CalendarMeeting[] | null {
  if (!home) return range && [...range];
  const listed = new Set(home.map((meeting) => meeting.id));
  return [...(range ?? []).filter((m) => !listed.has(m.id)), ...home];
}

/**
 * The strip's days from one range read. A weekend shows only when it holds a
 * meeting, and today always. Today joins the range, which keeps the meetings
 * already begun, with Home's own list, which is the fresher read. Before the
 * range answers, every other day is unread.
 */
export function calendarDays(
  today: ISODate,
  zone: string,
  home: readonly CalendarMeeting[] | undefined,
  range: RangeRead | undefined,
  partly = false,
): readonly CalendarDay[] {
  const { first, last } = calendarSpan(today);
  const lookup = range ? rangeLookup(range, zone, partly) : () => null;
  const minutes = new Map(range?.meetings.map((m) => [m.id, m.minutes]));
  const homeToday = home?.map((m) => ({
    ...m,
    minutes: minutes.get(m.id) ?? null,
  }));
  const days: CalendarDay[] = [];
  for (let day = first; day <= last; day = shiftCalendarDay(day, 1)) {
    const meetings =
      day === today ? todayOf(lookup(day), homeToday) : lookup(day);
    if (weekend(day) && day !== today && !meetings?.length) continue;
    days.push({
      day,
      meetings:
        meetings && [...meetings].sort((a, b) => startOf(a) - startOf(b)),
    });
  }
  return days;
}

/** Whether the reader's own calendar, read fresh and whole, holds no meeting today. */
export function calendarClearToday(
  range: RangeRead | "failed" | undefined,
  today: ISODate,
  zone: string,
): boolean {
  if (range === undefined || range === "failed" || range.stale) return false;
  return rangeLookup(range, zone)(today)?.length === 0;
}

/** How many meetings today holds, those already begun too; undefined while the calendar has not said. */
export function meetingsToday(
  range: RangeRead | "failed" | undefined,
  today: ISODate,
  zone: string,
  home: readonly Readonly<{ id: string }>[],
): number | undefined {
  if (range === undefined || range === "failed") return undefined;
  const read = rangeLookup(range, zone)(today);
  return read
    ? new Set([...read, ...home].map(({ id }) => id)).size
    : undefined;
}

/** Whether a meeting is still ahead: a timed one by its start, a dated one by its day. */
const ahead = (
  meeting: CalendarMeeting,
  day: ISODate,
  today: ISODate,
  now: number,
) => (meeting.precision === "day" ? day > today : Date.parse(meeting.at) > now);

/** The strip's next meeting. A meeting with a day and no time is ahead only from tomorrow. */
export function nextMeeting(
  days: readonly CalendarDay[],
  today: ISODate,
  now: number,
): CalendarMeeting | undefined {
  for (const { day, meetings } of days) {
    const found = meetings?.find((meeting) => ahead(meeting, day, today, now));
    if (found) return found;
  }
  return undefined;
}

/**
 * What the strip says when its empty days cannot be read as free: no calendar
 * feeds the list, or it could not be read. Undefined while that is unknown.
 */
export function diaryNote(
  range: RangeRead | "failed" | undefined,
  t: Translator,
): string | undefined {
  if (range === "failed") return t("daily.week.unread");
  if (range?.stale) return t("state.stale");
  if (range?.diary === "not_connected") return t("daily.week.notConnected");
  if (range?.diary === "unreadable") return t("daily.week.unread");
  return undefined;
}

/** Meetings that start before an earlier one of the day has ended. */
export function overlapping(meetings: readonly CalendarMeeting[]): Set<string> {
  const clash = new Set<string>();
  let endsAt = Number.NEGATIVE_INFINITY;
  for (const meeting of meetings) {
    if (meeting.precision === "day") continue;
    const start = Date.parse(meeting.at);
    if (start < endsAt) clash.add(meeting.id);
    if (meeting.minutes !== null) {
      endsAt = Math.max(endsAt, start + meeting.minutes * 60_000);
    }
  }
  return clash;
}

function fromActivity(activity: Activity, fallback: string): CalendarMeeting {
  return {
    id: activity.id,
    at: activity.occurred_at,
    precision: activity.occurred_precision,
    title: activity.subject?.trim() || fallback,
    minutes:
      activity.duration_seconds == null
        ? null
        : Math.round(activity.duration_seconds / 60),
  };
}

/**
 * One read of the reader's meetings over the strip's days, after Home has
 * answered, cached by reader and dates. Canceled and withheld meetings are left out.
 */
export function useCalendarRange(
  today: ISODate,
  zone: string,
  enabled: boolean,
): RangeRead | "failed" | undefined {
  const t = useT();
  const reader = useViewerId();
  const { first, last } = calendarSpan(today);
  // A meeting with a day and no time sits at midnight UTC. The reader's own
  // day bounds can miss it, so the window reaches both.
  const after = startOfDayInZone(first, zone);
  const before = startOfDayInZone(last, zone, 1);
  const utcAfter = `${first}T00:00:00Z`;
  const utcBefore = `${shiftCalendarDay(last, 1)}T00:00:00Z`;
  const query = useQuery({
    // Under "activities", so every meeting write that refreshes activities refreshes it.
    queryKey: ["activities", "daily-calendar", reader, first, last, zone],
    enabled: enabled && reader !== undefined,
    staleTime: 5 * 60_000,
    queryFn: async () =>
      unwrap(
        await api.GET("/activities", {
          params: {
            query: {
              my_meetings: true,
              kind: ["meeting"],
              occurred_after: after < utcAfter ? after : utcAfter,
              occurred_before: before > utcBefore ? before : utcBefore,
              sort: "occurred_at",
              limit: RANGE_LIMIT,
            },
          },
        }),
      ),
  });
  if (!query.data) return query.isError ? "failed" : undefined;
  const { data: rows, page } = query.data;
  // Taken before the filters below, which may drop every row of a full page.
  const cutAt = page.has_more
    ? Date.parse(rows.at(-1)?.occurred_at ?? after)
    : undefined;
  const meetings = rows
    .filter(
      (row) =>
        !row.meeting_canceled_by &&
        row.meeting_status !== "canceled" &&
        row.content_state !== "withheld",
    )
    .map((row) => fromActivity(row, t("timeline.kind.meeting")))
    .filter((meeting) => {
      const day = activityDate(meeting.at, meeting.precision, zone);
      return day >= first && day <= last;
    });
  return {
    meetings,
    cutAt,
    diary: query.data.calendar,
    stale: query.isError,
  };
}
