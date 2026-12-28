// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useRef } from "react";
import type { components } from "../../api/schema";
import { TriangleAlert } from "../../design-system/icons";
import { Popover } from "../../design-system/popover";
import { activityTimeOfDay } from "../../format/activitywhen";
import { calendarDay } from "../../format/calendarday";
import type { ISODate } from "../../format/datepattern";
import { dateTileParts } from "../../format/datetile";
import { formatDayLong, formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { replaceDial } from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import { itemTitle } from "../../lib/worklistcopy";
import {
  type CalendarDay,
  type CalendarMeeting,
  calendarClearToday,
  calendarDays,
  diaryNote,
  nextMeeting,
  overlapping,
  startOf,
  useCalendarRange,
} from "./daily.week.range";
import { useSectionView } from "./home.currency";
import "./daily.week.css";

type WorklistItem = components["schemas"]["WorklistItem"];

/**
 * The reader's meetings over seven working days, one line under the tabs. A
 * day names its next meeting and counts the rest; the count opens the day.
 * A day not read stays blank rather than reading as free.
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
  const next = nextMeeting(days, today, now);
  const note = diaryNote(range, t);
  // A narrow strip opens on today. The meetings read afterwards widen their
  // days and push today along, so it follows until the reader scrolls.
  const strip = useRef<HTMLElement>(null);
  const opened = useRef<number>(undefined);
  const shownDays = days.length;
  const settled = range !== undefined;
  useEffect(() => {
    const nav = strip.current;
    const cell = nav?.querySelector<HTMLElement>("[data-today]");
    if (!nav || !cell || shownDays === 0) return;
    const moved =
      settled &&
      opened.current !== undefined &&
      Math.abs(nav.scrollLeft - opened.current) > 1;
    if (moved) return;
    nav.scrollLeft = cell.offsetLeft;
    opened.current = nav.scrollLeft;
  }, [shownDays, settled]);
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
            marksUnread={range !== undefined && !note}
            free={day.day === today && calendarClearToday(range, today, zone)}
            onOpenMeeting={onOpenMeeting}
          />
        ))}
      </ol>
      {note && <p className="daily-cal-note">{note}</p>}
    </nav>
  );
}

function CalendarDayCell({
  day,
  today,
  now,
  nextId,
  marksUnread,
  free,
  onOpenMeeting,
}: Readonly<{
  day: CalendarDay;
  today: ISODate;
  now: number;
  nextId: string | undefined;
  /** Off while the calendar loads, and when the strip's note says why its days are unread. */
  marksUnread: boolean;
  /** Today, once the reader's own calendar says that nothing is on. */
  free: boolean;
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
          next={lead.id === nextId}
          past={day.day < today || startOf(lead) <= now}
          onOpenMeeting={onOpenMeeting}
        />
      )}
      {!day.meetings && marksUnread && (
        <span className="daily-cal-unread">{t("daily.week.dayUnread")}</span>
      )}
      {free && !lead && (
        <span className="daily-cal-unread">{t("daily.week.free")}</span>
      )}
    </li>
  );
}

function ChipFace({
  meeting,
  extra,
  clash = false,
}: Readonly<{ meeting: CalendarMeeting; extra: number; clash?: boolean }>) {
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
        <span
          className="daily-cal-extra t-num"
          data-clash={clash || undefined}
          aria-hidden="true"
        >
          {clash && <TriangleAlert />}+{formatNumber(extra, locale)}
        </span>
      )}
    </>
  );
}

function DayChip({
  day,
  meetings,
  lead,
  next,
  past,
  onOpenMeeting,
}: Readonly<{
  day: ISODate;
  meetings: readonly CalendarMeeting[];
  lead: CalendarMeeting;
  next: boolean;
  past: boolean;
  onOpenMeeting: (activityId: string) => void;
}>) {
  const t = useT();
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
  // The count takes a warning sign when two of the day's meetings overlap; the opened day names which.
  const clash = overlapping(meetings).size > 0;
  return (
    <Popover
      dialog
      onHover
      className="daily-cal-chip"
      panelClassName="daily-cal-peek"
      label={
        <span className="daily-cal-face" {...flags}>
          <ChipFace meeting={lead} extra={extra} clash={clash} />
          <span className="sr-only">
            {plural("daily.week.moreLabel", extra, {
              count: formatNumber(extra, locale),
            })}
            {clash && `, ${t("daily.week.overlap")}`}
          </span>
        </span>
      }
    >
      <DayPeek
        dayName={dayName}
        meetings={meetings}
        onOpenMeeting={onOpenMeeting}
      />
    </Popover>
  );
}

function DayPeek({
  dayName,
  meetings,
  onOpenMeeting,
}: Readonly<{
  dayName: string;
  meetings: readonly CalendarMeeting[];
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
          <li key={meeting.id}>
            <button
              type="button"
              className="daily-cal-peek-row"
              onClick={() => onOpenMeeting(meeting.id)}
            >
              <span className="daily-cal-peek-time t-num">
                {activityTimeOfDay(meeting.at, meeting.precision, locale, zone)}
              </span>
              <span className="daily-cal-peek-open">{meeting.title} →</span>
              {clash.has(meeting.id) && (
                <span className="daily-cal-clash">
                  {t("daily.week.overlap")}
                </span>
              )}
            </button>
          </li>
        ))}
      </ul>
      <div className="daily-cal-peek-foot">
        <button
          type="button"
          className="daily-cal-peek-all"
          onClick={() => replaceDial("daily", "meetings")}
        >
          {t("daily.week.all")} →
        </button>
      </div>
    </>
  );
}
