// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId } from "react";
import type { components } from "../../api/schema";
import { formatActivityWhen } from "../../format/activitywhen";
import { calendarDay } from "../../format/calendarday";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { useViewerZone } from "../../lib/viewerzone";
import { SectionHead } from "./daily.section";
import { overlapping, useCalendarRange } from "./daily.week.range";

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
  const clash = overlapping(range.meetings);
  if (!rows.length && range.cutAt === undefined)
    return range.stale ? (
      <p className="daily-foot">{t("state.stale")}</p>
    ) : null;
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
                {formatActivityWhen(row.at, row.precision, locale, zone)}
              </span>
            </button>
          </li>
        ))}
      </ul>
      {range.cutAt !== undefined && (
        <p className="daily-foot">{t("daily.calendar.partial")}</p>
      )}
      {range.stale && <p className="daily-foot">{t("state.stale")}</p>}
    </section>
  );
}
