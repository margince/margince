// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** A deal decided or moved on a day of the week, its amount formatted. */
export type WeekOutcome = Readonly<{
  key: string;
  result: "won" | "lost" | "moved";
  // The deal's name ("Airwallex").
  title: string;
  amount?: string;
  href?: string;
  onOpen?: () => void;
}>;

/** One day of a closed week: what we did, counted, and how deals went. */
export type WeekDay = Readonly<{
  // The calendar day, `yyyy-mm-dd`.
  day: string;
  emails: number;
  calls: number;
  meetings: number;
  outcomes: readonly WeekOutcome[];
}>;

/** Where a day's column stands on the canvas, in pixels. */
export type WeekColumn = Readonly<{
  left: number;
  width: number;
  centre: number;
}>;

// The share of a weekday's width an empty weekend day keeps. It stays, so
// the week still reads Monday to Sunday.
const QUIET_WEEKEND = 0.4;

export function workOf(day: WeekDay): number {
  return day.emails + day.calls + day.meetings;
}

export function holdsNothing(day: WeekDay): boolean {
  return workOf(day) === 0 && day.outcomes.length === 0;
}

function isWeekend(day: string): boolean {
  const weekday = new Date(`${day}T00:00:00Z`).getUTCDay();
  return weekday === 0 || weekday === 6;
}

/** The days' columns across the canvas, a quiet weekend day narrower. */
export function weekColumns(
  days: readonly WeekDay[],
  canvasPx: number,
): WeekColumn[] {
  const weights = days.map((day) =>
    isWeekend(day.day) && holdsNothing(day) ? QUIET_WEEKEND : 1,
  );
  const total = weights.reduce((sum, weight) => sum + weight, 0);
  let left = 0;
  return weights.map((weight) => {
    const width = total > 0 ? (weight / total) * canvasPx : 0;
    const column = { left, width, centre: left + width / 2 };
    left += width;
    return column;
  });
}

/** The outcome a day's label names: a win first, else the first with an amount. */
export function leadOutcome(day: WeekDay): WeekOutcome | undefined {
  return (
    day.outcomes.find(
      (outcome) => outcome.result === "won" && outcome.amount,
    ) ?? day.outcomes.find((outcome) => outcome.amount)
  );
}
