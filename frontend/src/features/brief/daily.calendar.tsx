// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId } from "react";
import type { components } from "../../api/schema";
import { activityTimeOfDay } from "../../format/activitywhen";
import { calendarDay } from "../../format/calendarday";
import { formatDayLong } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { useViewerZone } from "../../lib/viewerzone";
import { SectionHead } from "./daily.section";
import {
  type CalendarDay,
  calendarDays,
  overlapping,
  useCalendarRange,
} from "./daily.week.range";

type WorklistItem = components["schemas"]["WorklistItem"];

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
  const zone = useViewerZone();
  const now = useNow(60_000);
  const today = calendarDay(new Date(now), zone);
  const range = useCalendarRange(today, zone, true);
  if (range === "failed")
    return <p className="daily-foot">{t("common.error")}</p>;
  if (!range) return <p className="daily-foot">{t("common.loading")}</p>;
  const days = calendarDays(today, zone, undefined, range, true);
  // Today's list stands above, so today adds only what that list left out.
  const listed = new Set(meetings.map((m) => m.id));
  const past = days
    .filter((day) => day.day <= today)
    .map((day) =>
      day.day === today
        ? {
            day: today,
            meetings: day.meetings?.filter((m) => !listed.has(m.id)) ?? null,
          }
        : day,
    )
    .filter((day) => day.day < today || !!day.meetings?.length);
  return (
    <>
      <DayColumns
        title={t("daily.calendar.ahead")}
        days={days.filter((day) => day.day > today)}
        onOpenMeeting={onOpenMeeting}
      />
      <DayColumns
        title={t("daily.calendar.past")}
        days={past}
        onOpenMeeting={onOpenMeeting}
      />
      {range.cutAt !== undefined && (
        <p className="daily-foot">{t("daily.calendar.partial")}</p>
      )}
      {range.stale && <p className="daily-foot">{t("state.stale")}</p>}
    </>
  );
}

/** A few days side by side. A day with nothing on it says so, and one not read says that. */
function DayColumns({
  title,
  days,
  onOpenMeeting,
}: Readonly<{
  title: string;
  days: readonly CalendarDay[];
  onOpenMeeting: (id: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const titleId = useId();
  if (!days.some((day) => day.meetings?.length)) return null;
  return (
    <section className="daily-section" aria-labelledby={titleId}>
      <SectionHead id={titleId} title={title} />
      <ol className="daily-days">
        {days.map((day) => (
          <li key={day.day}>
            <p className="daily-days-name">
              <time dateTime={day.day}>
                {formatDayLong(day.day, locale, zone)}
              </time>
            </p>
            {day.meetings?.length ? (
              <DayMeetings
                meetings={day.meetings}
                onOpenMeeting={onOpenMeeting}
              />
            ) : (
              <p className="daily-foot">
                {t(day.meetings ? "daily.week.free" : "daily.week.dayUnread")}
              </p>
            )}
          </li>
        ))}
      </ol>
    </section>
  );
}

function DayMeetings({
  meetings,
  onOpenMeeting,
}: Readonly<{
  meetings: NonNullable<CalendarDay["meetings"]>;
  onOpenMeeting: (id: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const clash = overlapping(meetings);
  return (
    <ul className="daily-next-list">
      {meetings.map((row) => (
        <li key={row.id}>
          <button
            type="button"
            className="daily-next-row"
            onClick={() => onOpenMeeting(row.id)}
          >
            <span className="daily-entry-name">
              {row.title}
              {clash.has(row.id) && (
                <>
                  {" "}
                  <span className="daily-cal-clash">
                    {t("daily.week.overlap")}
                  </span>
                </>
              )}
            </span>
            <span className="daily-entry-due t-num">
              {activityTimeOfDay(row.at, row.precision, locale, zone)}
            </span>
          </button>
        </li>
      ))}
    </ul>
  );
}
