// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { formatDayRange } from "../../format/format";
import { startOfDayInZone } from "../../format/timezone";
import type { Locale } from "../../i18n";

/** The seven days from a Monday as one span, "8 – 14 Dec". */
export function weekRangeLabel(
  start: string,
  locale: Locale,
  zone: string,
  month: "long" | "short" = "long",
): string {
  return formatDayRange(
    start,
    startOfDayInZone(start, zone, 6),
    locale,
    zone,
    month,
  );
}
