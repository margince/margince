// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { useEffect, useId, useRef } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Popover } from "../../design-system/popover";
import {
  activityDate,
  activityTimeOfDay,
  formatActivityWhen,
} from "../../format/activitywhen";
import { calendarDay, shiftCalendarDay } from "../../format/calendarday";
import type { ISODate } from "../../format/datepattern";
import { dateTileParts } from "../../format/datetile";
import { formatDayLong, formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { startOfDayInZone } from "../../format/timezone";
import { useLocale, usePlural, useT } from "../../i18n";
import { unwrap } from "../../lib/problem";
import { useViewerId } from "../../lib/session";
import { replaceDial } from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import { itemTitle } from "../../lib/worklistcopy";
import { SectionHead } from "./daily.section";
import { useSectionView } from "./home.currency";
import "./daily.week.css";

type WorklistItem = components["schemas"]["WorklistItem"];
type Activity = components["schemas"]["Activity"];
type Precision = components["schemas"]["OccurredPrecision"];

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

const startOf = (meeting: CalendarMeeting) =>
  meeting.precision === "day"
    ? Number.POSITIVE_INFINITY
    : Date.parse(meeting.at);

type RangeRead = Readonly<{
  meetings: readonly CalendarMeeting[];
  cut: boolean;
}>;

/** The meetings the range read holds for a day, or null for a day it did not
 *  reach: a cut page leaves its last day and those after it uncounted. */
function rangeLookup(range: RangeRead, zone: string) {
  const dayOf = (meeting: CalendarMeeting) =>
    activityDate(meeting.at, meeting.precision, zone);
  const byDay = new Map<string, CalendarMeeting[]>();
  for (const meeting of range.meetings) {
    byDay.set(dayOf(meeting), [...(byDay.get(dayOf(meeting)) ?? []), meeting]);
  }
  const lastRead = range.meetings.at(-1);
  const cutFrom = range.cut && lastRead ? dayOf(lastRead) : undefined;
  return (day: ISODate): CalendarMeeting[] | null =>
    cutFrom !== undefined && day >= cutFrom ? null : (byDay.get(day) ?? []);
}

/**
 * The strip's days from one range read. A weekend shows only when it holds a
 * meeting, and today always. Today is Home's own list once Home answered,
 * as the Meetings page shows it, with each meeting's length from the range;
 * before the read answers every other day is unread.
 */
export function calendarDays(
  today: ISODate,
  zone: string,
  home: readonly CalendarMeeting[] | undefined,
  range: RangeRead | undefined,
): readonly CalendarDay[] {
  const { first, last } = calendarSpan(today);
  const lookup = range ? rangeLookup(range, zone) : () => null;
  const minutes = new Map(range?.meetings.map((m) => [m.id, m.minutes]));
  const homeToday = home?.map((m) => ({
    ...m,
    minutes: minutes.get(m.id) ?? null,
  }));
  const days: CalendarDay[] = [];
  for (let day = first; day <= last; day = shiftCalendarDay(day, 1)) {
    const meetings = (day === today ? homeToday : undefined) ?? lookup(day);
    if (weekend(day) && day !== today && !meetings?.length) continue;
    days.push({
      day,
      meetings:
        meetings && [...meetings].sort((a, b) => startOf(a) - startOf(b)),
    });
  }
  return days;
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
function useCalendarRange(
  today: ISODate,
  zone: string,
  enabled: boolean,
): RangeRead | "failed" | undefined {
  const t = useT();
  const reader = useViewerId();
  const { first, last } = calendarSpan(today);
  const query = useQuery({
    queryKey: ["daily", "calendar", reader, first, last, zone],
    enabled: enabled && reader !== undefined,
    staleTime: 5 * 60_000,
    queryFn: async () =>
      unwrap(
        await api.GET("/activities", {
          params: {
            query: {
              my_meetings: true,
              kind: ["meeting"],
              occurred_after: startOfDayInZone(first, zone),
              occurred_before: startOfDayInZone(last, zone, 1),
              sort: "occurred_at",
              limit: RANGE_LIMIT,
            },
          },
        }),
      ),
  });
  if (!query.data) return query.isError ? "failed" : undefined;
  const meetings = query.data.data
    .filter(
      (row) =>
        !row.meeting_canceled_by &&
        row.meeting_status !== "canceled" &&
        row.content_state !== "withheld",
    )
    .map((row) => fromActivity(row, t("timeline.kind.meeting")));
  return { meetings, cut: query.data.page.has_more };
}

/**
 * The reader's meetings over seven working days, one line under the tabs: a
 * day names its next meeting and counts the rest, and the count opens the
 * day. A day not read stays blank rather than reading as free.
 */
export function DailyWeek({
  meetings,
  section,
  read,
  onOpenMeeting,
}: Readonly<{
  meetings: readonly WorklistItem[] | undefined;
  section: Parameters<typeof useSectionView>[0];
  read: Parameters<typeof useSectionView>[2];
  onOpenMeeting: (activityId: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const today = calendarDay(new Date(now), zone);
  const home = meetings?.flatMap((item): CalendarMeeting[] =>
    item.due_at
      ? [
          {
            id: item.id,
            at: item.due_at,
            precision: item.occurred_precision,
            title: itemTitle(item, t, locale),
            minutes: null,
          },
        ]
      : [],
  );
  // Home's list stands for today only once its calendar section answered.
  const answered = useSectionView(section, home?.length ?? 0, read).answered;
  const range = useCalendarRange(today, zone, meetings !== undefined);
  const days = calendarDays(
    today,
    zone,
    answered ? home : undefined,
    range === "failed" ? undefined : range,
  );
  const next = days
    .flatMap((day) => day.meetings ?? [])
    .find((meeting) => startOf(meeting) > now);
  // A narrow strip opens on today, the way the paper's reader looks first.
  const strip = useRef<HTMLElement>(null);
  const shownDays = days.length;
  useEffect(() => {
    const nav = strip.current;
    const cell = nav?.querySelector<HTMLElement>("[data-today]");
    if (nav && cell && shownDays > 0) nav.scrollLeft = cell.offsetLeft;
  }, [shownDays]);
  return (
    <nav
      ref={strip}
      className="daily-cal"
      aria-label={t("daily.week.stripLabel")}
    >
      <ol className="daily-cal-days">
        {days.map((day) => (
          <CalendarDayCell
            key={day.day}
            day={day}
            today={today}
            now={now}
            nextId={next?.id}
            onOpenMeeting={onOpenMeeting}
          />
        ))}
      </ol>
    </nav>
  );
}

function CalendarDayCell({
  day,
  today,
  now,
  nextId,
  onOpenMeeting,
}: Readonly<{
  day: CalendarDay;
  today: ISODate;
  now: number;
  nextId: string | undefined;
  onOpenMeeting: (activityId: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const name = dateTileParts(day.day, locale, zone);
  const isToday = day.day === today;
  const list = day.meetings ?? [];
  // Today names the meeting coming up, or the last one once all have begun.
  const lead =
    (isToday && list.find((meeting) => startOf(meeting) > now)) ||
    (isToday ? list.at(-1) : list[0]);
  return (
    <li
      className="daily-cal-day"
      data-today={isToday || undefined}
      data-past={day.day < today || undefined}
      data-busy={list.length > 0 || undefined}
    >
      <time
        className="daily-cal-name"
        dateTime={day.day}
        aria-current={isToday ? "date" : undefined}
      >
        <span>{isToday ? t("daily.week.today") : name.weekday}</span>
        <span className="t-num">{name.day}</span>
      </time>
      <span className="daily-cal-axis" aria-hidden="true" />
      {lead && (
        <DayChip
          day={day.day}
          meetings={list}
          lead={lead}
          today={isToday}
          next={lead.id === nextId}
          past={day.day < today || startOf(lead) <= now}
          onOpenMeeting={onOpenMeeting}
        />
      )}
    </li>
  );
}

function ChipFace({
  meeting,
  extra,
}: Readonly<{ meeting: CalendarMeeting; extra: number }>) {
  const { locale } = useLocale();
  const zone = useViewerZone();
  const clock = activityTimeOfDay(meeting.at, meeting.precision, locale, zone);
  return (
    <>
      {clock && (
        <time className="daily-cal-time t-num" dateTime={meeting.at}>
          {clock}
        </time>
      )}
      <span className="daily-cal-title">{meeting.title}</span>
      {extra > 0 && (
        <span className="daily-cal-extra t-num" aria-hidden="true">
          +{formatNumber(extra, locale)}
        </span>
      )}
    </>
  );
}

function DayChip({
  day,
  meetings,
  lead,
  today,
  next,
  past,
  onOpenMeeting,
}: Readonly<{
  day: ISODate;
  meetings: readonly CalendarMeeting[];
  lead: CalendarMeeting;
  today: boolean;
  next: boolean;
  past: boolean;
  onOpenMeeting: (activityId: string) => void;
}>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const dayName = formatDayLong(day, locale, zone);
  const line = (meeting: CalendarMeeting) =>
    [
      activityTimeOfDay(meeting.at, meeting.precision, locale, zone),
      meeting.title,
    ]
      .filter(Boolean)
      .join(" · ");
  const flags = {
    "data-next": next || undefined,
    "data-past": past || undefined,
  };
  if (meetings.length === 1) {
    return (
      <button
        type="button"
        className="daily-cal-chip"
        {...flags}
        title={`${dayName}, ${line(lead)}`}
        onClick={() => onOpenMeeting(lead.id)}
      >
        <ChipFace meeting={lead} extra={0} />
      </button>
    );
  }
  const extra = meetings.length - 1;
  return (
    <Popover
      dialog
      className="daily-cal-chip"
      panelClassName="daily-cal-peek"
      label={
        <span
          className="daily-cal-face"
          {...flags}
          title={meetings.map(line).join("\n")}
        >
          <ChipFace meeting={lead} extra={extra} />
          <span className="sr-only">
            {plural("daily.week.moreLabel", extra, {
              count: formatNumber(extra, locale),
            })}
          </span>
        </span>
      }
    >
      <DayPeek
        dayName={dayName}
        meetings={meetings}
        today={today}
        onOpenMeeting={onOpenMeeting}
      />
    </Popover>
  );
}

function DayPeek({
  dayName,
  meetings,
  today,
  onOpenMeeting,
}: Readonly<{
  dayName: string;
  meetings: readonly CalendarMeeting[];
  today: boolean;
  onOpenMeeting: (activityId: string) => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const clash = overlapping(meetings);
  return (
    <>
      <div className="daily-cal-peek-head">
        <strong>{dayName}</strong>
        <span>
          {plural("daily.week.count", meetings.length, {
            count: formatNumber(meetings.length, locale),
          })}
        </span>
      </div>
      <ul className="daily-cal-peek-rows">
        {meetings.map((meeting) => (
          <li key={meeting.id} className="daily-cal-peek-row">
            <span className="daily-cal-peek-time t-num">
              {activityTimeOfDay(meeting.at, meeting.precision, locale, zone)}
            </span>
            <button
              type="button"
              className="daily-cal-peek-open"
              onClick={() => onOpenMeeting(meeting.id)}
            >
              {meeting.title} →
            </button>
            {clash.has(meeting.id) && (
              <span className="daily-cal-clash">{t("daily.week.overlap")}</span>
            )}
          </li>
        ))}
      </ul>
      {today && (
        <div className="daily-cal-peek-foot">
          <button
            type="button"
            className="daily-cal-peek-open"
            onClick={() => replaceDial("daily", "meetings")}
          >
            {t("daily.week.all")} →
          </button>
        </div>
      )}
    </>
  );
}

// The Meetings page lists the strip's other days from the same range read,
// so opening it sends no second request.
export function DailyCalendar({
  meetings,
  onOpenMeeting,
}: Readonly<{
  meetings: readonly WorklistItem[];
  onOpenMeeting: (id: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const range = useCalendarRange(calendarDay(new Date(now), zone), zone, true);
  const title = useId();
  if (range === "failed")
    return <p className="daily-foot">{t("common.error")}</p>;
  if (!range) return <p className="daily-foot">{t("common.loading")}</p>;
  const shown = new Set(meetings.map((m) => m.id));
  const rows = range.meetings.filter((row) => !shown.has(row.id));
  if (!rows.length && !range.cut) return null;
  return (
    <section className="daily-section" aria-labelledby={title}>
      <SectionHead id={title} title={t("daily.calendar.range")} />
      <ul className="daily-next-list">
        {rows.map((row) => (
          <li key={row.id}>
            <button
              type="button"
              className="daily-next-row"
              onClick={() => onOpenMeeting(row.id)}
            >
              <span className="daily-entry-name">{row.title}</span>
              <span className="daily-entry-due t-num">
                {formatActivityWhen(row.at, row.precision, locale, zone)}
              </span>
            </button>
          </li>
        ))}
      </ul>
      {range.cut && <p className="daily-foot">{t("daily.calendar.partial")}</p>}
    </section>
  );
}
