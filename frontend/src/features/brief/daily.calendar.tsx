// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId } from "react";
import type { components } from "../../api/schema";
import { activityTimeOfDay } from "../../format/activitywhen";
import { calendarDay } from "../../format/calendarday";
import { formatDayLong, formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { useViewerZone } from "../../lib/viewerzone";
import { SectionHead } from "./daily.section";
import {
  type CalendarDay,
  type CalendarMeeting,
  calendarDays,
  overlapping,
  startOf,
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
  const clash = new Set(
    days.flatMap((day) => [...overlapping(day.meetings ?? [])]),
  );
  // Today's list stands above, so today adds only what that list left out.
  // What is still ahead joins the coming days, and what has begun the past.
  const listed = new Set(meetings.map((m) => m.id));
  const rest = days
    .find((day) => day.day === today)
    ?.meetings?.filter((m) => !listed.has(m.id));
  const begun = (m: CalendarMeeting) => startOf(m) <= now;
  const part = (shown: CalendarMeeting[] | undefined) =>
    shown?.length ? [{ day: today, meetings: shown }] : [];
  const past = [
    ...days.filter((day) => day.day < today),
    ...part(rest?.filter(begun)),
  ];
  const common = { clash, onOpenMeeting };
  return (
    <>
      <DayColumns
        title={t("daily.calendar.ahead")}
        days={[
          ...part(rest?.filter((m) => !begun(m))),
          ...days.filter((day) => day.day > today),
        ]}
        {...common}
      />
      <DayColumns
        title={t("daily.calendar.past")}
        days={past.some((day) => day.meetings?.length) ? past : []}
        {...common}
      />
      {range.cutAt !== undefined && (
        <p className="daily-foot">{t("daily.calendar.partial")}</p>
      )}
      {range.stale && <p className="daily-foot">{t("state.stale")}</p>}
    </>
  );
}

/** In the page's head: how many meetings today holds, those already begun too. */
export function TodayCount({ count }: Readonly<{ count: number | undefined }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  if (!count) return null;
  return (
    <span className="daily-foot t-num">
      {plural("daily.meetings.today", count, {
        count: formatNumber(count, locale),
      })}
    </span>
  );
}

/** A few days side by side. A day with nothing on it says so, and one not read says that. */
function DayColumns({
  title,
  days,
  clash,
  onOpenMeeting,
}: Readonly<{
  title: string;
  days: readonly CalendarDay[];
  /** The meetings that start before an earlier one of their day has ended. */
  clash: ReadonlySet<string>;
  onOpenMeeting: (id: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const titleId = useId();
  if (!days.some((day) => day.meetings)) return null;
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
                clash={clash}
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
  clash,
  onOpenMeeting,
}: Readonly<{
  meetings: NonNullable<CalendarDay["meetings"]>;
  clash: ReadonlySet<string>;
  onOpenMeeting: (id: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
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
