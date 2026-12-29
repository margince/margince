// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId, useState } from "react";
import type { components } from "../../api/schema";
import { ArrowRight } from "../../design-system/icons";
import { Panel } from "../../design-system/panel";
import { SurfaceState } from "../../design-system/surfacestate";
import { calendarDay } from "../../format/calendarday";
import { useNow } from "../../format/now";
import { useT } from "../../i18n";
import type { HomeDeals } from "../../lib/homedeals";
import { useAddressWriters } from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import { MeetingBriefDrawer } from "./brief.deferred";
import { byStart, MeetingRow, started } from "./brief.schedule";
import { TodayCount } from "./daily.calendar";
import { DailyStrip } from "./daily.empty";
import { DAILY_PAGE_PARAM } from "./daily.pages";
import { SectionHead } from "./daily.section";
import { diaryNote, meetingsToday, useCalendarRange } from "./daily.week.range";
import { useSectionView } from "./home.currency";

type WorklistItem = components["schemas"]["WorklistItem"];
type SectionRead = Parameters<typeof useSectionView>[2];

/** Today's meetings under their head, or one band that says the calendar is clear. */
export function MeetingsPage({
  data,
  read,
  onOpenMeeting,
}: Readonly<{
  data: HomeDeals | undefined;
  read: SectionRead;
  onOpenMeeting: (activityId: string) => void;
}>) {
  const t = useT();
  const titleId = useId();
  const { replaceDial } = useAddressWriters();
  const meetings = data?.meetings ?? [];
  const view = useSectionView(data?.sections.meetings, meetings.length, read);
  const zone = useViewerZone();
  const now = useNow(60_000);
  const today = calendarDay(new Date(now), zone);
  const range = useCalendarRange(today, zone, data !== undefined);
  // The calendar is clear only when the reader's own calendar says so.
  const clear =
    range !== "failed" && range?.diary === "connected" && !range.stale
      ? t("daily.empty.meetingsNote")
      : diaryNote(range, t);
  const count = meetingsToday(range, today, zone, meetings);
  return (
    <section className="daily-section" aria-labelledby={titleId}>
      <SectionHead
        id={titleId}
        title={t("daily.page.meetings")}
        more={<TodayCount count={count} />}
      />
      {view.currency === "confirmed_empty" ? (
        <DailyStrip
          title={t("daily.empty.meetings")}
          words={{ plain: clear }}
          action={
            <button
              type="button"
              className="link-button daily-arrow-link"
              onClick={() => replaceDial(DAILY_PAGE_PARAM, undefined)}
            >
              {t("daily.page.back")}
              <ArrowRight aria-hidden="true" />
            </button>
          }
        />
      ) : (
        <HomeMeetings
          items={meetings}
          section={data?.sections.meetings}
          read={read}
          onOpenMeeting={onOpenMeeting}
        />
      )}
    </section>
  );
}

/**
 * Today's meetings, from the Home read. The next timed meeting says how soon it
 * starts and opens its brief; every title opens the meeting.
 */
function HomeMeetings({
  items,
  section,
  read,
  onOpenMeeting,
}: Readonly<{
  items: readonly WorklistItem[];
  section: Parameters<typeof useSectionView>[0];
  read: SectionRead;
  onOpenMeeting: (id: string) => void;
}>) {
  const t = useT();
  const now = useNow(60_000);
  const [prepFor, setPrepFor] = useState<string | null>(null);
  // Mounted from the first open on, so closing the brief plays its exit.
  const [asked, setAsked] = useState(false);
  const meetings = byStart([...items]);
  const next = meetings.find(
    (item) =>
      item.occurred_precision !== "day" &&
      item.due_at !== undefined &&
      !started(item, now),
  );
  const view = useSectionView(section, meetings.length, read);
  return (
    <>
      <Panel title={t("brief.panel.schedule")} titleLevel={3} flatHead>
        <SurfaceState
          state={view.state}
          emptyLabel={t("brief.rail.quietSchedule")}
          loadingLabel={t("brief.panel.schedule")}
          detail={view.detail}
        >
          {meetings.map((item) => (
            <MeetingRow
              key={item.id}
              item={item}
              onOpenMeeting={onOpenMeeting}
              onPrepare={
                item === next
                  ? (id) => {
                      setPrepFor(id);
                      setAsked(true);
                    }
                  : undefined
              }
              countdownFrom={item === next ? now : undefined}
              started={started(item, now)}
            />
          ))}
        </SurfaceState>
      </Panel>
      {asked && (
        <MeetingBriefDrawer
          activityId={prepFor}
          open={prepFor !== null}
          onClose={() => setPrepFor(null)}
        />
      )}
    </>
  );
}
