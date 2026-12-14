// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The one live fact a record list row carries about where its record stands.
// Each list decides its own signal from the row, and `RowSignalView` draws
// every kind. So a table cell, a phone row and a card that share a decider agree.

import {
  type ActivityMoment,
  activityAgeParts,
  activityCalendarDays,
} from "../format/activitywhen";
import type { AgeParts } from "../format/format";

export type RowSignal =
  /** A deal the server marks stalled, idle for `days`. */
  | Readonly<{ kind: "stalled"; days: number }>
  /** No touch for `days`, past the list's quiet span. */
  | Readonly<{ kind: "quiet"; days: number }>
  /** The last touch, inside the quiet span. */
  | Readonly<{ kind: "touched"; age: AgeParts }>
  /** A deal nothing has happened on yet. */
  | Readonly<{ kind: "untouched" }>
  /** An account the server's ladder calls stale that nobody has touched. */
  | Readonly<{ kind: "neverTouched" }>
  /** A lead's first reply is owed; `soon` once the server calls it at risk. */
  | Readonly<{ kind: "replyDue"; within: AgeParts; soon: boolean }>
  /** A lead's first reply is past its deadline. */
  | Readonly<{ kind: "replyOverdue"; by: AgeParts }>
  /** The next open task: its due instant first, then its subject. */
  | Readonly<{
      kind: "nextStep";
      due: string | null;
      overdueDays: number;
      subject: string | null;
    }>;

/**
 * The last touch, or how long the record has been quiet once `isQuiet` calls
 * its silent days quiet. Null when nothing has touched it yet.
 */
export function touchSignal(
  last: ActivityMoment | null,
  now: number,
  zone: string,
  isQuiet: (days: number) => boolean = () => false,
): RowSignal | null {
  if (!last) {
    return null;
  }
  const days = activityCalendarDays(last, now, zone);
  if (isQuiet(days)) {
    return { kind: "quiet", days };
  }
  return { kind: "touched", age: activityAgeParts(last, now, zone) };
}

/** The moment a row's `last_activity_at` names, instant unless it says day. */
export function lastActivityMoment(
  row: Readonly<{
    last_activity_at?: string | null;
    last_activity_precision?: ActivityMoment["precision"] | null;
  }>,
): ActivityMoment | null {
  if (!row.last_activity_at) {
    return null;
  }
  return {
    at: row.last_activity_at,
    precision: row.last_activity_precision ?? "instant",
  };
}

const MINUTE_MS = 60_000;
const HOUR_MS = 60 * MINUTE_MS;
const DAY_MS = 24 * HOUR_MS;

/**
 * A span of elapsed time in its largest whole unit. A first-reply deadline is
 * set in minutes, so its countdown is not a calendar count.
 */
export function spanAge(ms: number): AgeParts {
  const span = Math.max(0, ms);
  if (span >= DAY_MS) {
    return { unit: "day", count: Math.floor(span / DAY_MS) };
  }
  if (span >= HOUR_MS) {
    return { unit: "hour", count: Math.floor(span / HOUR_MS) };
  }
  return { unit: "minute", count: Math.floor(span / MINUTE_MS) };
}
