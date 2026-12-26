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
import { DayLine } from "./daily.dayline";
import { SectionHead } from "./daily.section";
import {
  type CalendarDay,
  calendarDays,
  nextMeeting,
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
  // Today's list stands above, so today adds only what that list left out.
  const listed = new Set(meetings.map((m) => m.id));
  const all = calendarDays(today, zone, undefined, range, true);
  const days = all.map((day) =>
    day.day === today
      ? {
          ...day,
          meetings: day.meetings?.filter((m) => !listed.has(m.id)) ?? null,
        }
      : day,
  );
  const ahead = days.filter((day) => day.day > today);
  const before = days.filter(
    (day) => day.day < today || (day.day === today && !!day.meetings?.length),
  );
  const nextId = nextMeeting(all, today, now)?.id;
  const common = { now, nextId, onOpenMeeting };
  return (
    <>
      <DayColumns title={t("daily.calendar.ahead")} days={ahead} {...common} />
      <DayColumns title={t("daily.calendar.past")} days={before} {...common} />
      {range.cutAt !== undefined && (
        <p className="daily-foot">{t("daily.calendar.partial")}</p>
      )}
      {range.stale && <p className="daily-foot">{t("state.stale")}</p>}
    </>
  );
}

/** A few days side by side: each with its line, and every meeting on it. */
function DayColumns({
  title,
  days,
  now,
  nextId,
  onOpenMeeting,
}: Readonly<{
  title: string;
  days: readonly CalendarDay[];
  now: number;
  nextId: string | undefined;
  onOpenMeeting: (id: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const titleId = useId();
  if (!days.some((day) => day.meetings?.length)) return null;
  return (
    <section className="daily-section" aria-labelledby={titleId}>
      <SectionHead as="h3" id={titleId} title={title} />
      <ol className="daily-days">
        {days.map((day) => {
          const clash = overlapping(day.meetings ?? []);
          return (
            <li key={day.day}>
              <p className="daily-days-name">
                <time dateTime={day.day}>
                  {formatDayLong(day.day, locale, zone)}
                </time>
              </p>
              <DayLine meetings={day.meetings} nextId={nextId} now={now} />
              {day.meetings?.length ? (
                <ul>
                  {day.meetings.map((meeting) => (
                    <li key={meeting.id}>
                      <button
                        type="button"
                        className="daily-cal-row"
                        onClick={() => onOpenMeeting(meeting.id)}
                      >
                        <span className="daily-cal-time t-num">
                          {activityTimeOfDay(
                            meeting.at,
                            meeting.precision,
                            locale,
                            zone,
                          )}
                        </span>{" "}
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
              ) : (
                <p className="daily-foot">
                  {t(day.meetings ? "daily.week.free" : "daily.week.dayUnread")}
                </p>
              )}
            </li>
          );
        })}
      </ol>
    </section>
  );
}
