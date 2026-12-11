// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  activityCalendarDays,
  type OccurredPrecision,
} from "../format/activitywhen";
import { calendarDaysUntil } from "../format/daysuntil";

/** The facts a deal's signal is read from, in the board card's own names. */
export type DealSignalFacts = Readonly<{
  stalled?: boolean;
  /** The instant the deal's silence is measured from (`lib/idlebase`). */
  idleSince: string;
  idleSincePrecision?: OccurredPrecision;
  /** An open deal's expected close day; null or absent on any other deal. */
  closeDate?: string | null;
}>;

/** What is wrong with a deal, and for how many whole days. */
export type DealSignal = Readonly<{
  kind: "stalled" | "overdue";
  days: number;
}>;

/**
 * The one thing a deal's card warns about. A stall outranks a missed close
 * date: a deal nobody works will miss every date it is given. Null means
 * nothing is wrong, and the card states the close day in its place.
 */
export function dealSignal(
  deal: DealSignalFacts,
  now: number,
  zone: string,
): DealSignal | null {
  return stallSignal(deal, now, zone) ?? overdueSignal(deal, now, zone);
}

/**
 * The stall, counted in days since the deal's last activity. The server's stall
 * threshold does not reach the client, so the count is idle time, not time
 * stalled.
 */
export function stallSignal(
  deal: DealSignalFacts,
  now: number,
  zone: string,
): DealSignal | null {
  if (!deal.stalled) {
    return null;
  }
  const idle = {
    at: deal.idleSince,
    precision: deal.idleSincePrecision ?? "instant",
  };
  return { kind: "stalled", days: activityCalendarDays(idle, now, zone) };
}

/** The days an open deal is past its expected close day, on `zone`'s calendar. */
export function overdueSignal(
  deal: Pick<DealSignalFacts, "closeDate">,
  now: number,
  zone: string,
): DealSignal | null {
  if (!deal.closeDate) {
    return null;
  }
  const until = calendarDaysUntil(deal.closeDate, zone, new Date(now));
  return until < 0 ? { kind: "overdue", days: -until } : null;
}
