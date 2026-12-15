// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  calendarDaysBetween,
  formatDayMonthNearYear,
  formatWeekdayTime,
} from "../format/format";
import { formatRelativeTime } from "../format/relativetime";
import type { Locale } from "../i18n";

/** The day group a notice is listed under. */
export type NoticeDay = "today" | "yesterday" | "earlier";

export const NOTICE_DAYS: readonly NoticeDay[] = [
  "today",
  "yesterday",
  "earlier",
];

const DAY_MS = 86_400_000;
const WEEK_DAYS = 7;

// A server clock a little ahead of this one stamps a notice "in 1 minute".
function noLaterThan(createdAt: string, now: Date): Date {
  const at = new Date(createdAt);
  return at > now ? now : at;
}

/** Today and yesterday on the reader's calendar, and everything before. */
export function noticeDay(
  createdAt: string,
  now: Date,
  zone: string,
): NoticeDay {
  const days = calendarDaysBetween(noLaterThan(createdAt, now), now, zone);
  if (days <= 0) return "today";
  return days === 1 ? "yesterday" : "earlier";
}

/**
 * When a notice came, as short as it reads. Under a day it is the offset;
 * inside the week, weekday and time; beyond it, the date.
 */
export function noticeWhen(
  createdAt: string,
  now: Date,
  locale: Locale,
  zone: string,
): string {
  const at = noLaterThan(createdAt, now);
  if (now.getTime() - at.getTime() < DAY_MS) {
    return formatRelativeTime(at.toISOString(), locale, now);
  }
  if (calendarDaysBetween(at, now, zone) < WEEK_DAYS) {
    return formatWeekdayTime(createdAt, locale, zone);
  }
  return formatDayMonthNearYear(createdAt, locale, zone, now);
}
