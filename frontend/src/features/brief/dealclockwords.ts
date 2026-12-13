// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { calendarDay } from "../../format/calendarday";
import { formatDayMonth, formatTimeOfDay } from "../../format/format";
import { isRenderableZone } from "../../format/timezone";
import type { Locale } from "../../i18n";
import type { HomeDealRow } from "../../lib/homedeals";

/**
 * What stands beside the call button about the clock.
 * `none`: no timed due, no call, or both sides read the same clock.
 * `unknown`: the buyer's time zone is not on file.
 * `two`: the buyer's clock and the seller's, each with its day when they differ.
 */
export type DealClocks =
  | Readonly<{ kind: "none" }>
  | Readonly<{ kind: "unknown" }>
  | Readonly<{ kind: "two"; text: string }>;

/** "Europe/Berlin" is said as "Berlin". */
export function cityOf(zone: string): string {
  const last = zone.split("/").pop() ?? zone;
  return last.replaceAll("_", " ");
}

function clockIn(
  at: string,
  zone: string,
  locale: Locale,
  withDay: boolean,
): string {
  const time = formatTimeOfDay(at, locale, zone);
  const shown = withDay ? `${formatDayMonth(at, locale, zone)} ${time}` : time;
  return `${shown} ${cityOf(zone)}`;
}

/**
 * The buyer's clock and the seller's for the due time beside the call button.
 * The pair reads one clock when both zones show the same day and time, because
 * a second clock that says the same thing is noise.
 */
export function dealClocks(
  row: HomeDealRow,
  { locale, zone }: Readonly<{ locale: Locale; zone: string }>,
): DealClocks {
  const due = row.due;
  if (row.action?.kind !== "call" || !due?.has_time) return { kind: "none" };
  const buyerZone = row.contact?.time_zone;
  if (!buyerZone || !isRenderableZone(buyerZone)) return { kind: "unknown" };
  const at = new Date(due.at);
  const sameDay = calendarDay(at, buyerZone) === calendarDay(at, zone);
  const sameTime =
    formatTimeOfDay(due.at, locale, buyerZone) ===
    formatTimeOfDay(due.at, locale, zone);
  if (sameDay && sameTime) return { kind: "none" };
  const withDay = !sameDay;
  return {
    kind: "two",
    text: `${clockIn(due.at, buyerZone, locale, withDay)} / ${clockIn(due.at, zone, locale, withDay)}`,
  };
}
