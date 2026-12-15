// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { PanelBody } from "../../design-system/panel";
import {
  StandingTimeline,
  type WeekDay,
  type WeekOutcome,
} from "../../design-system/standingtimeline";
import { calendarDay, shiftCalendarDay } from "../../format/calendarday";
import { formatMoneyWhole } from "../../format/format";
import { type Locale, useLocale, useT } from "../../i18n";
import { useCompanyZone } from "../../lib/companyzone";
import { dealHref } from "../../lib/homedealrow";
import type { WeeklyReview } from "./brief.queries";
import { weekRangeLabel } from "./brief.weekrange";

type ReviewDeal = WeeklyReview["deals"][number];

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

/** Whether the week zoom has anything to say. A reader who may not read
 *  activities and has no deal outcome gets no pane, since the empty line would
 *  claim a quiet week nobody could see. */
export function showsWeekZoom(review: WeeklyReview): boolean {
  return (
    !review.meetings_withheld || carriesWork(review) || review.deals.length > 0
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
    const done = work.get(day);
    return {
      day,
      emails: done?.emails_sent ?? 0,
      calls: done?.calls_logged ?? 0,
      meetings: done?.meetings_held ?? 0,
      outcomes: outcomes.get(day) ?? [],
    };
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
