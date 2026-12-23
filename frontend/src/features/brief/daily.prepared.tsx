// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { calendarDay } from "../../format/calendarday";
import { formatDayMonth, formatTimeOfDay } from "../../format/format.dates";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import type { HomeDeals } from "../../lib/homedeals";
import { useViewerZone } from "../../lib/viewerzone";

/** When the edition was prepared, or when its next review is due. */
export function DailyPrepared({ data }: Readonly<{ data: HomeDeals }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const review = data.review;
  if (!review || review.coverage === "unavailable") return null;
  const waiting = review.coverage === "pending" && !review.as_of;
  const at = waiting ? review.next_review : review.as_of;
  if (!at || (waiting && !(Date.parse(at) > now))) return null;
  const today =
    calendarDay(new Date(now), zone) === calendarDay(new Date(at), zone);
  const clock = formatTimeOfDay(at, locale, zone);
  const time = today
    ? clock
    : [formatDayMonth(at, locale, zone), clock].join(" · ");
  const label = waiting ? "home.meta.retry" : "home.meta.prepared";
  return <span>{t(label, { time })}</span>;
}
