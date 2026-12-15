// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { PanelBody } from "../../design-system/panel";
import {
  StandingTimeline,
  type WeekDay,
  type WeekOutcome,
} from "../../design-system/standingtimeline";
import { holdsNothing } from "../../design-system/standingtimeline.weekscale";
import { calendarDay, shiftCalendarDay } from "../../format/calendarday";
import { formatMoneyWhole } from "../../format/format";
import { type Locale, useLocale, useT } from "../../i18n";
import { useCompanyZone } from "../../lib/companyzone";
import { dealHref } from "../../lib/homedealrow";
import type { WeeklyReview } from "./brief.queries";
import { weekRangeLabel } from "./brief.weekrange";

type ReviewDeal = WeeklyReview["deals"][number];
type DailyWork = NonNullable<WeeklyReview["daily_activity"]>[number];

function workDay(
  day: string,
  done: DailyWork | undefined,
  outcomes: WeekOutcome[],
): WeekDay {
  return {
    day,
    emails: done?.emails_sent ?? 0,
    calls: done?.calls_logged ?? 0,
    meetings: done?.meetings_held ?? 0,
    outcomes,
  };
}

function outcomeOf(deal: ReviewDeal, locale: Locale): WeekOutcome {
  const minor = deal.amount_minor_at_close;
  const currency = deal.currency_at_close;
  const href = dealHref({ id: deal.deal_id });
  return {
    key: deal.deal_id,
    result: deal.outcome,
    title: deal.label,
    ...(minor != null && currency
      ? { amount: formatMoneyWhole(minor, currency, locale, { rounded: true }) }
      : {}),
    ...(href ? { href } : {}),
  };
}

/** Whether the review froze the days of work. A review written before they were
 *  kept, or read by a seat that may not read activities, carries none. */
export function carriesWork(review: WeeklyReview): boolean {
  return (review.daily_activity?.length ?? 0) > 0;
}

/** Whether the week zoom has anything to draw. A week with no deal and no
 *  counted work gets no pane: its empty line would repeat the head, or claim a
 *  quiet week a review without its days never measured. */
export function showsWeekZoom(review: WeeklyReview): boolean {
  return (
    review.deals.length > 0 ||
    (review.daily_activity ?? []).some(
      (done) => !holdsNothing(workDay(done.day, done, [])),
    )
  );
}

/** Monday to Sunday of the reported week, with the work counted per day. Each
 *  listed deal stands on the company day it closed or moved; one stamped
 *  outside the week stands on the nearest end, so it is never dropped. */
export function weekDays(
  review: WeeklyReview,
  locale: Locale,
  zone: string,
): WeekDay[] {
  const work = new Map(
    (review.daily_activity ?? []).map((day) => [day.day, day]),
  );
  const first = review.local_week_start;
  const last = shiftCalendarDay(first, 6);
  const withinWeek = (day: string) => {
    if (day < first) return first;
    return day > last ? last : day;
  };
  const outcomes = new Map<string, WeekOutcome[]>();
  for (const deal of review.deals) {
    const stamped = calendarDay(new Date(deal.occurred_at), zone);
    const day = withinWeek(stamped);
    outcomes.set(day, [...(outcomes.get(day) ?? []), outcomeOf(deal, locale)]);
  }
  return Array.from({ length: 7 }, (_, index) => {
    const day = shiftCalendarDay(first, index);
    return workDay(day, work.get(day), outcomes.get(day) ?? []);
  });
}

/** The closed week in day columns: deal outcomes above, our work below. */
export function WeekZoom({ review }: Readonly<{ review: WeeklyReview }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useCompanyZone();
  const start = review.local_week_start;
  const week = weekRangeLabel(start, locale, zone, "short");
  return (
    <PanelBody>
      <StandingTimeline
        scale="week"
        withWork={carriesWork(review)}
        days={weekDays(review, locale, zone)}
        label={t("brief.weekly.zoom.label", { week })}
        empty={t("brief.weekly.zoom.empty", { week })}
      />
    </PanelBody>
  );
}
