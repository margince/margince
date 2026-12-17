// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Eyebrow } from "../../design-system/eyebrow";
import { formatDayLong } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import type { ScheduledSend } from "./scheduledqueue";
import { type Day, relativeDay } from "./scheduledtimeline";

/** One block per calendar day. Yesterday, today and tomorrow are said in words,
 *  so the reader need not work out which day "Tuesday 20 October" is. */
export function TimelineDays({
  days,
  now,
  zone,
  renderRow,
}: Readonly<{
  days: readonly Day[];
  now: Date;
  zone: string;
  renderRow: (send: ScheduledSend) => ReactNode;
}>) {
  const t = useT();
  const { locale } = useLocale();
  return (
    <ol className="scheduledsends-days">
      {days.map(({ day, at, sends }) => {
        const relative = relativeDay(day, now, zone);
        const date = formatDayLong(at, locale, zone);
        return (
          <li key={day} className="scheduledsends-day">
            <Eyebrow as="h2" size="xsmall" className="scheduledsends-dayname">
              {relative ? (
                <>
                  <span className="scheduledsends-relative">
                    {t(`sched.day.${relative}`)}
                  </span>{" "}
                  · {date}
                </>
              ) : (
                date
              )}
            </Eyebrow>
            <ol className="scheduledsends-list">{sends.map(renderRow)}</ol>
          </li>
        );
      })}
    </ol>
  );
}
