// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Skeleton } from "../../design-system/atoms";
import { Eyebrow } from "../../design-system/eyebrow";
import { Panel, PanelRow } from "../../design-system/panel";
import { middayInstant } from "../../format/calendarday";
import { formatDayLong, formatDayMonthNearYear } from "../../format/format";
import { weekStart } from "../../format/weekstart";
import { useLocale, useT } from "../../i18n";
import type { ScheduledSend } from "./scheduledqueue";
import { VerbFaces } from "./scheduledsends.verbs";
import { type Day, relativeDay, relativeWeek } from "./scheduledtimeline";

// Not role="list" on the rows: PanelRow passes no role through.
export function DaySurface({ children }: Readonly<{ children: ReactNode }>) {
  return (
    <Panel className="scheduledsends-surface">
      <ul className="scheduledsends-list">
        {children}
        <VerbFaces />
      </ul>
    </Panel>
  );
}

/** A day and its rows on the rail, as blank lines while a read is out. */
export function GhostDay() {
  return (
    <div className="scheduledsends-day" aria-hidden="true">
      <Skeleton width="10rem" />
      <DaySurface>
        {(["first", "second", "third"] as const).map((row) => (
          <li key={row}>
            <PanelRow className="scheduledsends-send">
              <span className="scheduledsends-rail" />
              <Skeleton width="2.5rem" />
              <span className="scheduledsends-head">
                <Skeleton width="60%" />
              </span>
              <span className="scheduledsends-caption">
                <Skeleton width="35%" />
              </span>
            </PanelRow>
          </li>
        ))}
      </DaySurface>
    </div>
  );
}

/** A day's name, with yesterday, today and tomorrow said in words, so the
 *  reader need not work out which day "Tuesday 20 October" is. */
function DayName({ day, at, now, zone }: Readonly<GroupName>) {
  const t = useT();
  const { locale } = useLocale();
  const relative = relativeDay(day, now, zone);
  const date = formatDayLong(at, locale, zone);
  if (!relative) return date;
  return (
    <>
      <span className="scheduledsends-relative">
        {t(`sched.day.${relative}`)}
      </span>
      {" · "}
      {date}
    </>
  );
}

function WeekName({ day, now, zone }: Readonly<GroupName>) {
  const t = useT();
  const { locale } = useLocale();
  const relative = relativeWeek(day, now, zone, weekStart(locale));
  if (relative) {
    return (
      <span className="scheduledsends-relative">
        {t(`sched.week.${relative}`)}
      </span>
    );
  }
  return t("sched.week.of", {
    date: formatDayMonthNearYear(middayInstant(day, zone), locale, zone, now),
  });
}

type GroupName = { day: string; at: string; now: Date; zone: string };

/** One block per calendar day, or per week where a log would be all headings. */
export function TimelineDays({
  days,
  by = "day",
  now,
  zone,
  renderRow,
}: Readonly<{
  days: readonly Day[];
  by?: "day" | "week";
  now: Date;
  zone: string;
  renderRow: (send: ScheduledSend) => ReactNode;
}>) {
  const Name = by === "week" ? WeekName : DayName;
  return (
    <ol className="scheduledsends-days">
      {days.map(({ day, at, sends }) => (
        <li key={day} className="scheduledsends-day">
          <Eyebrow as="h2" size="xsmall" className="scheduledsends-dayname">
            <Name day={day} at={at} now={now} zone={zone} />
          </Eyebrow>
          <DaySurface>{sends.map(renderRow)}</DaySurface>
        </li>
      ))}
    </ol>
  );
}
