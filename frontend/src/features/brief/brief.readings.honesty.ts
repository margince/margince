// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Worklist } from "../worklist/worklist.queries";

// What the day's sentence and card may CLAIM: whether the rows the day carries
// are the whole of it. Each is a question about the day's data that a test can
// ask directly.

// Whether a source that puts rows on the queue went unread. A failed side read
// such as the calendar status is named too. It carries no row, so it cannot
// make a queue count a floor. An entry without the flag reads as a lane.
export function laneUnread(day: Worklist): boolean {
  return day.sources_unavailable.some(
    (entry) => entry.contributes_rows !== false,
  );
}

// Whether the SCOPE itself was answered short.
//
// A capped team roster is not a bounded lane and not an unreadable source: every
// lane answered whole, over a membership that stopped at its cap. So every
// count is a floor, and none of the rows behind them looks short, which is why
// the server has to say it.
export function scopeWasCut(day: Worklist): boolean {
  return day.scope_truncated === true;
}

// The categories the server marked as stopped at a bound.
export function boundedCategories(day: Worklist): ReadonlySet<string> {
  const out = new Set<string>();
  for (const count of day.counts) {
    if (count.more_available) {
      out.add(count.category);
    }
  }
  return out;
}
