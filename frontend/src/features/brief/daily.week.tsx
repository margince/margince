// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { activityTimeOfDay } from "../../format/activitywhen";
import { formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { replaceDial } from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import { itemTitle } from "../../lib/worklistcopy";
import { byStart, started } from "./brief.schedule";

type WorklistItem = components["schemas"]["WorklistItem"];

/** How many of today's meetings the strip names before "+N". */
const SHOWN = 4;

/**
 * Today's meetings as one slim line under the tabs, earliest first, the past
 * ones quieter. Each opens its meeting; the rest are on the Meetings page.
 * Home reads today alone, so the strip shows no other day.
 */
export function DailyWeek({
  meetings,
  onOpenMeeting,
}: Readonly<{
  meetings: readonly WorklistItem[] | undefined;
  onOpenMeeting: (activityId: string) => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const now = useNow(60_000);
  if (!meetings) return <div className="daily-week" aria-hidden="true" />;
  const sorted = byStart([...meetings]);
  const rest = sorted.length - SHOWN;
  return (
    <nav className="daily-week" aria-label={t("daily.week.label")}>
      <span className="daily-week-day">{t("daily.week.today")}</span>
      {sorted.length === 0 ? (
        <span className="daily-week-none">{t("daily.week.none")}</span>
      ) : (
        <ol className="daily-week-list">
          {sorted.slice(0, SHOWN).map((item) => (
            <li key={item.id}>
              <button
                type="button"
                className="daily-week-meeting"
                data-past={started(item, now) || undefined}
                onClick={() => onOpenMeeting(item.id)}
              >
                <MeetingTime item={item} />
                <span className="daily-week-title">
                  {itemTitle(item, t, locale)}
                </span>
              </button>
            </li>
          ))}
        </ol>
      )}
      {rest > 0 && (
        <button
          type="button"
          className="daily-week-more t-num"
          aria-label={plural("daily.week.moreLabel", rest, {
            count: formatNumber(rest, locale),
          })}
          onClick={() => replaceDial("daily", "meetings")}
        >
          +{formatNumber(rest, locale)}
        </button>
      )}
    </nav>
  );
}

/** A meeting's start on the strip; a meeting known only by its day shows none. */
function MeetingTime({ item }: Readonly<{ item: WorklistItem }>) {
  const { locale } = useLocale();
  const zone = useViewerZone();
  if (!item.due_at) return null;
  const clock = activityTimeOfDay(
    item.due_at,
    item.occurred_precision,
    locale,
    zone,
  );
  if (!clock) return null;
  return (
    <time className="t-num" dateTime={item.due_at}>
      {clock}
    </time>
  );
}
