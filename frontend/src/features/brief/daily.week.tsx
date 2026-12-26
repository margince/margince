// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import type { components } from "../../api/schema";
import { ArrowRight } from "../../design-system/icons";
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
import { usePhoneViewport } from "../../lib/viewport";
import { itemTitle } from "../../lib/worklistcopy";
import { DayLine } from "./daily.dayline";
import { DAILY_PAGE_PARAM } from "./daily.pages";
import {
  type CalendarDay,
  type CalendarMeeting,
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
 * The reader's meetings over seven working days, a line of marks for each. A
 * day names the meeting it leads with; a press opens the meeting, or the day
 * when it holds more. A phone shows the marks alone and lists the day in hand
 * below. A day not read has a broken line rather than an empty one.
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
  const phone = usePhoneViewport();
  const [picked, setPicked] = useState<ISODate>();
  const shown = days.find((day) => day.day === (picked ?? today));
  const common = { today, now, nextId: next?.id, onOpenMeeting };
  return (
    <nav className="daily-cal" aria-label={t("daily.week.stripLabel")}>
      <ol className="daily-cal-days">
        {days.map((day) => (
          <li
            key={day.day}
            className="daily-cal-day"
            data-today={day.day === today || undefined}
            data-past={day.day < today || undefined}
            data-shown={(phone && day === shown) || undefined}
          >
            {phone ? (
              <DayPick
                day={day}
                shown={day === shown}
                onPick={() => setPicked(day.day)}
                {...common}
              />
            ) : (
              <DayCell day={day} {...common} />
            )}
          </li>
        ))}
      </ol>
      {phone && shown && <PickedDay day={shown} {...common} />}
      {note && <p className="daily-cal-note">{note}</p>}
    </nav>
  );
}

type DayProps = Readonly<{
  day: CalendarDay;
  today: ISODate;
  now: number;
  nextId: string | undefined;
  onOpenMeeting: (activityId: string) => void;
}>;

function DayName({ day, today }: Pick<DayProps, "day" | "today">) {
  const t = useT();
  const { locale } = useLocale();
  const name = dateTileParts(day.day, locale, useViewerZone());
  const isToday = day.day === today;
  return (
    <time
      className="daily-cal-name"
      dateTime={day.day}
      aria-current={isToday ? "date" : undefined}
    >
      <span>{isToday ? t("daily.week.today") : name.weekday}</span>{" "}
      <span className="t-num">{name.day}</span>
    </time>
  );
}

/** A day's meetings from the one it leads with: today the next, else the first. */
function fromLead(
  { day, meetings }: CalendarDay,
  today: ISODate,
  now: number,
): readonly CalendarMeeting[] {
  const list = meetings ?? [];
  if (day !== today) return list;
  const next = list.findIndex((meeting) => startOf(meeting) > now);
  return next < 0 ? list.slice(-1) : list.slice(next);
}

function useClock() {
  const { locale } = useLocale();
  const zone = useViewerZone();
  return (meeting: CalendarMeeting) =>
    activityTimeOfDay(meeting.at, meeting.precision, locale, zone);
}

/** One day on a phone's strip: its name and its marks. A press lists it below. */
function DayPick({
  day,
  shown,
  onPick,
  today,
  now,
  nextId,
}: Omit<DayProps, "onOpenMeeting"> &
  Readonly<{ shown: boolean; onPick: () => void }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const count = day.meetings?.length;
  return (
    <button
      type="button"
      className="daily-cal-pick"
      aria-pressed={shown}
      onClick={onPick}
    >
      <DayName day={day} today={today} />
      <DayLine meetings={day.meetings} nextId={nextId} now={now} />
      {count !== undefined && (
        <span className="sr-only">
          {plural("daily.week.count", count, {
            count: formatNumber(count, locale),
          })}
        </span>
      )}
    </button>
  );
}

/** How many of a day's meetings a phone lists before the way to all of them. */
const LISTED = 3;

/** The day a phone shows under its strip. */
function PickedDay({ day, today, now, onOpenMeeting }: DayProps) {
  const t = useT();
  const { locale } = useLocale();
  const clock = useClock();
  const rows = fromLead(day, today, now);
  const clash = overlapping(day.meetings ?? []);
  const more = rows.length - LISTED;
  if (!rows.length)
    return day.meetings && day.day === today ? (
      <p className="daily-cal-none">{t("daily.week.none")}</p>
    ) : day.meetings ? (
      <p className="daily-cal-none">{t("daily.week.free")}</p>
    ) : null;
  return (
    <div className="daily-cal-picked">
      <ul>
        {rows.slice(0, LISTED).map((meeting, at) => (
          <li key={meeting.id} data-lead={at === 0 || undefined}>
            <button
              type="button"
              className="daily-cal-row"
              onClick={() => onOpenMeeting(meeting.id)}
            >
              <span className="daily-cal-time t-num">{clock(meeting)}</span>{" "}
              <span className="daily-cal-title">{meeting.title}</span>
              {clash.has(meeting.id) && (
                <span className="daily-cal-clash">
                  {t("daily.week.overlap")}
                </span>
              )}
            </button>
          </li>
        ))}
      </ul>
      <button
        type="button"
        className="link-button daily-arrow-link"
        onClick={() => replaceDial(DAILY_PAGE_PARAM, "meetings")}
      >
        {t("daily.week.all")}
        {more > 0 && (
          <span className="t-num"> (+{formatNumber(more, locale)})</span>
        )}
        <ArrowRight aria-hidden="true" />
      </button>
    </div>
  );
}

/** What a day says under its line: the meeting it leads with, then the rest. */
function DayWords({
  day,
  today,
  now,
}: Pick<DayProps, "day" | "today" | "now">) {
  const t = useT();
  const { locale } = useLocale();
  const clock = useClock();
  const [lead, ...rest] = fromLead(day, today, now);
  if (!lead)
    return day.day === today && day.meetings ? (
      <span className="daily-cal-rest">{t("daily.week.none")}</span>
    ) : null;
  const clash = [...rest, lead].find((meeting) =>
    overlapping(day.meetings ?? []).has(meeting.id),
  );
  const named = day.day === today ? rest.slice(0, 1) : [];
  const more = rest.length - named.length;
  return (
    <>
      <span className="daily-cal-lead">
        <span className="daily-cal-time t-num">{clock(lead)}</span>{" "}
        <span className="daily-cal-title">{lead.title}</span>
      </span>
      {(rest.length > 0 || clash) && (
        <span className="daily-cal-rest">
          {clash && (
            <span className="daily-cal-clash">
              {t("daily.week.overlap")} {clock(clash)}
            </span>
          )}
          {!clash &&
            named.map((meeting) => (
              <span key={meeting.id}>
                <span className="t-num">{clock(meeting)}</span> {meeting.title}
              </span>
            ))}
          {(clash ? rest.length : more) > 0 && (
            <span className="t-num" aria-hidden="true">
              +{formatNumber(clash ? rest.length : more, locale)}
            </span>
          )}
        </span>
      )}
    </>
  );
}

/** One day on the strip. A day of one meeting opens it; a fuller one opens the day. */
function DayCell({ day, today, now, nextId, onOpenMeeting }: DayProps) {
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const clock = useClock();
  const list = day.meetings ?? [];
  const face = (
    <>
      <DayName day={day} today={today} />
      <DayLine meetings={day.meetings} nextId={nextId} now={now} />
      <DayWords day={day} today={today} now={now} />
    </>
  );
  const [only] = list;
  if (!only) return <div className="daily-cal-cell">{face}</div>;
  const dayName = formatDayLong(day.day, locale, zone);
  if (list.length === 1)
    return (
      <button
        type="button"
        className="daily-cal-cell"
        title={[dayName, clock(only), only.title].filter(Boolean).join(" · ")}
        onClick={() => onOpenMeeting(only.id)}
      >
        {face}
      </button>
    );
  return (
    <Popover
      dialog
      onHover
      className="daily-cal-cell"
      panelClassName="daily-cal-peek"
      label={
        <>
          {face}
          <span className="sr-only">
            {plural("daily.week.count", list.length, {
              count: formatNumber(list.length, locale),
            })}
          </span>
        </>
      }
    >
      <DayPeek
        dayName={dayName}
        meetings={list}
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
          onClick={() => replaceDial(DAILY_PAGE_PARAM, "meetings")}
        >
          {t("daily.week.all")} →
        </button>
      </div>
    </>
  );
}
