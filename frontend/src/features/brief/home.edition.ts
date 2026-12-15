// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  calendarDaysBetween,
  formatDayMonthNearYear,
  formatTimeOfDay,
} from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { useViewerZone } from "../../lib/viewerzone";

/** A moment as the paper names it: "09:40" today, "yesterday 17:20", else "13 Dec, 17:20". */
export function useEditionWhen(): (at: number | string) => string {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  return (at) => {
    const iso = new Date(at).toISOString();
    const time = formatTimeOfDay(iso, locale, zone);
    const days = calendarDaysBetween(new Date(iso), new Date(now), zone);
    if (days <= 0) return time;
    if (days === 1) return t("home.when.yesterday", { time });
    return t("home.when.on", {
      date: formatDayMonthNearYear(iso, locale, zone, new Date(now)),
      time,
    });
  };
}
