// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type ActivityMoment,
  activityDaysAway,
} from "../../format/activitywhen";

// How long ago an instant fell, against the read's own `as_of` and never the
// reader's clock. `undefined` is TODAY, decided here and nowhere else: zero
// days is today, and a NEGATIVE span is skew between a timestamp and the read
// instant, which no slot may print.
export function daysAgo(
  { at, precision }: ActivityMoment,
  asOf: string,
  zone: string,
): number | undefined {
  const days = -activityDaysAway(at, precision, Date.parse(asOf), zone, zone);
  return days > 0 ? days : undefined;
}
