// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { SurfaceState } from "../../design-system/surfacestate";
import { activityTimeOfDay } from "../../format/activitywhen";
import { formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { replaceDial } from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import { itemTitle } from "../../lib/worklistcopy";
import { byStart, started } from "./brief.schedule";
import { useSectionView } from "./home.currency";

type WorklistItem = components["schemas"]["WorklistItem"];

/** How many of today's meetings the strip names before "+N". */
const SHOWN = 4;

/**
 * Which meetings the strip names: the next one and those after it, with the
 * last one that began before it, so the next meeting is never cut off by
 * meetings already over. `next` is that meeting's place in `shown`.
 */
export function stripWindow(
  sorted: readonly WorklistItem[],
  now: number,
): Readonly<{ shown: readonly WorklistItem[]; next: number; rest: number }> {
  const upcoming = sorted.findIndex((item) => !started(item, now));
  const from =
    upcoming < 0
      ? Math.max(0, sorted.length - SHOWN)
      : Math.max(0, Math.min(upcoming - 1, sorted.length - SHOWN));
  const shown = sorted.slice(from, from + SHOWN);
  return {
    shown,
    next: upcoming < 0 ? -1 : upcoming - from,
    rest: sorted.length - shown.length,
  };
}

/**
 * Today's meetings as one slim line under the tabs, earliest first, the past
 * ones quieter and the next one marked. Each opens its meeting; the rest are
 * on the Meetings page. Home reads today alone, so the strip shows no other
 * day. "No meetings" is said only for a calendar that answered.
 */
export function DailyWeek({
  meetings,
  section,
  read,
  onOpenMeeting,
}: Readonly<{
  meetings: readonly WorklistItem[] | undefined;
  section: Parameters<typeof useSectionView>[0];
  read: Parameters<typeof useSectionView>[2];
  onOpenMeeting: (activityId: string) => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const now = useNow(60_000);
  const sorted = byStart([...(meetings ?? [])]);
  const view = useSectionView(section, sorted.length, read);
  const { shown, next, rest } = stripWindow(sorted, now);
  return (
    <nav className="daily-week" aria-label={t("daily.week.label")}>
      <span className="daily-week-day">{t("daily.week.today")}</span>
      <SurfaceState
        state={view.state}
        emptyLabel={t("daily.week.none")}
        loadingLabel={t("daily.week.label")}
        loadingLines={1}
        detail={view.detail}
      >
        {shown.length > 0 && (
          <ol className="daily-week-list">
            {shown.map((item, at) => (
              <li key={item.id}>
                <button
                  type="button"
                  className="daily-week-meeting"
                  data-past={started(item, now) || undefined}
                  data-next={at === next || undefined}
                  title={itemTitle(item, t, locale)}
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
      </SurfaceState>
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
