// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

export type WeekOutcome = Readonly<{
  key: string;
  result: "won" | "lost" | "moved";
  title: string;
  amount?: string;
  href?: string;
  onOpen?: () => void;
}>;

export type WeekDay = Readonly<{
  // `yyyy-mm-dd`.
  day: string;
  emails: number;
  calls: number;
  meetings: number;
  outcomes: readonly WeekOutcome[];
}>;

export type WeekColumn = Readonly<{
  left: number;
  width: number;
  centre: number;
}>;

// Not 0: an empty weekend day stays, so the week still reads Monday to Sunday.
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

export function leadOutcome(day: WeekDay): WeekOutcome | undefined {
  return (
    day.outcomes.find(
      (outcome) => outcome.result === "won" && outcome.amount,
    ) ?? day.outcomes.find((outcome) => outcome.amount)
  );
}
