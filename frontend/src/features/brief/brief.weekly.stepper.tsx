// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ChevronLeft, ChevronRight } from "lucide-react";
import { Button } from "../../design-system/atoms";
import { calendarDay, shiftCalendarDay } from "../../format/calendarday";
import { useNow } from "../../format/now";
import { useT } from "../../i18n";
import { useCompanyZone } from "../../lib/companyzone";
import { useUrlParams } from "../../lib/urlstate";

/** The two steps between weeks; a step with nowhere to go stays disabled. */
export function WeekStepButtons({
  earlier,
  later,
}: Readonly<{
  earlier: (() => void) | undefined;
  later: (() => void) | undefined;
}>) {
  const t = useT();
  return (
    <nav
      className="brief-report-stepper"
      aria-label={t("brief.weekly.pickWeek")}
    >
      <Button
        variant="ghost"
        iconOnly
        aria-label={t("brief.report.earlier")}
        disabled={earlier === undefined}
        onClick={earlier}
      >
        <ChevronLeft aria-hidden="true" />
      </Button>
      <Button
        variant="ghost"
        iconOnly
        aria-label={t("brief.report.later")}
        disabled={later === undefined}
        onClick={later}
      >
        <ChevronRight aria-hidden="true" />
      </Button>
    </nav>
  );
}

/** Monday of the week a day falls in. */
function mondayOf(day: string): string {
  const weekday = new Date(`${day}T12:00:00Z`).getUTCDay();
  return shiftCalendarDay(day, -((weekday + 6) % 7));
}

/**
 * A team's week one Monday earlier or later. Nothing lists a team's weeks, so a
 * step can land on a week with no snapshot, which the page says; the newest
 * week a step reaches is the one that closed last.
 */
export function TeamWeekStepper({
  week,
}: Readonly<{ week: string | undefined }>) {
  const [params, setParams] = useUrlParams();
  const zone = useCompanyZone();
  const now = useNow(60 * 60_000);
  if (week === undefined) return null;
  const thisMonday = mondayOf(calendarDay(new Date(now), zone));
  const newest = shiftCalendarDay(thisMonday, -7);
  const open = (next: string) => {
    const map = new Map(params);
    if (next >= newest) map.delete("week");
    else map.set("week", next);
    setParams(map);
  };
  return (
    <WeekStepButtons
      earlier={() => open(shiftCalendarDay(week, -7))}
      later={week < newest ? () => open(shiftCalendarDay(week, 7)) : undefined}
    />
  );
}
