// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { useId } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { dayStartIso } from "../../design-system/recordtimeline";
import { SurfaceState } from "../../design-system/surfacestate";
import {
  activityTimeOfDay,
  formatActivityWhen,
} from "../../format/activitywhen";
import { calendarDay } from "../../format/calendarday";
import { formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { unwrap } from "../../lib/problem";
import { useViewerId } from "../../lib/session";
import { displayedSubject } from "../../lib/systemdisplay";
import { replaceDial } from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import { itemTitle } from "../../lib/worklistcopy";
import { byStart, started } from "./brief.schedule";
import { SectionHead } from "./daily.deals";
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

// The front page needs only today's remaining meetings. Read the surrounding
// dates only when the reader opens the Meetings page.
export function DailyCalendar({
  meetings,
  onOpenMeeting,
}: Readonly<{
  meetings: readonly WorklistItem[];
  onOpenMeeting: (id: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const day = calendarDay(new Date(now), zone);
  const reader = useViewerId();
  const title = useId();
  const schedule = useQuery({
    queryKey: ["activities", "daily-calendar", reader, day, zone],
    enabled: !!reader,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/activities", {
          signal,
          params: {
            query: {
              kind: ["meeting"],
              my_meetings: true,
              occurred_after: dayStartIso(day, zone, -3),
              occurred_before: dayStartIso(day, zone, 7),
              limit: 100,
              sort: "occurred_at",
            },
          },
        }),
      ),
  });
  if (schedule.isError && !schedule.data)
    return <p className="daily-foot">{t("common.error")}</p>;
  if (!schedule.data)
    return <p className="daily-foot">{t("common.loading")}</p>;
  const shown = new Set(meetings.map((m) => m.id));
  const rows = schedule.data.data.filter(
    (row) =>
      row.kind === "meeting" &&
      !shown.has(row.id) &&
      row.meeting_status !== "canceled" &&
      row.content_state !== "withheld",
  );
  if (!rows.length && !schedule.data.page.has_more && !schedule.isError)
    return null;
  return (
    <section className="daily-section" aria-labelledby={title}>
      <SectionHead id={title} title={t("daily.calendar.range")} />
      {schedule.isError && <p className="daily-foot">{t("state.stale")}</p>}
      <ul className="daily-next-list">
        {rows.map((row) => (
          <li key={row.id}>
            <button
              type="button"
              className="daily-next-row"
              onClick={() => onOpenMeeting(row.id)}
            >
              <span className="daily-entry-name">
                {displayedSubject(row) || t("home.source.meeting")}
              </span>
              <span className="daily-entry-due t-num">
                {formatActivityWhen(
                  row.occurred_at,
                  row.occurred_precision,
                  locale,
                  zone,
                )}
              </span>
            </button>
          </li>
        ))}
      </ul>
      {schedule.data.page.has_more && (
        <p className="daily-foot">{t("daily.calendar.partial")}</p>
      )}
    </section>
  );
}
