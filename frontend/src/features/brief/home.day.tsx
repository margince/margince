// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import type { components } from "../../api/schema";
import { IndexLine } from "../../design-system/indexline";
import { SheetSection } from "../../design-system/sheetsection";
import {
  type DayMark,
  StandingTimeline,
} from "../../design-system/standingtimeline";
import { onTheClock } from "../../design-system/standingtimeline.dayscale";
import { activityDate } from "../../format/activitywhen";
import { formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { dayInZone } from "../../format/timezone";
import { useLocale, useT } from "../../i18n";
import { type HomeDeals, homeDealsKey } from "../../lib/homedeals";
import { useViewerZone } from "../../lib/viewerzone";
import { itemTitle } from "../../lib/worklistcopy";
import { openWithTool } from "../../lib/worklistrouting";
import { MeetingBriefDrawer } from "./brief.deferred";
import { openQueue } from "./brief.queue";
import { type DayDoors, dayMarks } from "./home.daymarks";
import { useWhen } from "./home.otherdue";

type WorklistItem = components["schemas"]["WorklistItem"];

const QUEUE_DOOR = (key: string, tool?: Parameters<DayDoors["queue"]>[1]) =>
  openWithTool(() => openQueue(key), tool);

/** The marks of the reader's day, the same for the strip and the index's words. */
function useDayMarks(
  data: HomeDeals | undefined,
  meeting: DayDoors["meeting"],
): DayMark[] {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const when = useWhen();
  const now = useNow(60_000);
  return useMemo(() => {
    if (!data) return [];
    const doors: DayDoors = { meeting, queue: QUEUE_DOOR };
    return dayMarks(
      data,
      { t, locale, zone, now, otherWhen: (item) => when(item, now) },
      doors,
    );
  }, [data, t, locale, zone, now, when, meeting]);
}

/** A day draws its strip only when something is on today's clock (DESIGN: "Your day"). */
function drawsStrip(
  items: readonly DayMark[],
  day: string,
  zone: string,
): boolean {
  return items.some(
    (item) =>
      onTheClock(item) && activityDate(item.at, item.precision, zone) === day,
  );
}

const noMeetingDoor = () => {};

/**
 * The day's late and any-time work as words in the index line, on a day that
 * draws no strip. Each count opens the Worklist on the first of its marks.
 */
export function DayIndex({ data }: Readonly<{ data: HomeDeals }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const items = useDayMarks(data, noMeetingDoor);
  const day = dayInZone(Date.parse(data.as_of), zone);
  if (drawsStrip(items, day, zone)) return null;
  const groups = [
    {
      key: "late",
      label: t("home.index.late"),
      marks: items.filter((item) => item.late),
    },
    {
      key: "any",
      label: t("home.index.anyTime"),
      marks: items.filter((item) => !item.late && item.precision === "day"),
    },
  ].filter((group) => group.marks.length > 0);
  if (groups.length === 0) return null;
  return (
    <IndexLine
      label={t("home.day.label")}
      scope={t("home.index.today")}
      entries={groups.map(({ key, label, marks }) => ({
        key,
        label,
        count: formatNumber(marks.length, locale),
        onPress: marks[0]?.onOpen,
      }))}
    />
  );
}

export function HomeDay({
  data,
  pending,
}: Readonly<{ data: HomeDeals | undefined; pending: boolean }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const today = dayInZone(now, zone);
  const readDay = data ? dayInZone(Date.parse(data.as_of), zone) : today;
  const queryClient = useQueryClient();
  // A tab left open past midnight holds yesterday's plan until Home reads again.
  // At mount a read of another day is the server's day, not a stale tab.
  const [openedOn] = useState(today);
  useEffect(() => {
    if (today !== openedOn && readDay !== today) {
      void queryClient.invalidateQueries({ queryKey: homeDealsKey });
    }
  }, [readDay, today, openedOn, queryClient]);
  // Kept after closing, so the brief plays its exit under its own title.
  const [brief, setBrief] = useState<Readonly<{
    item: WorklistItem;
    open: boolean;
  }> | null>(null);
  // One door for the mount, so the day's marks are not built again each render.
  const [openMeeting] = useState(
    () => (item: WorklistItem) => setBrief({ item, open: true }),
  );
  const items = useDayMarks(data, openMeeting);
  if (!data) {
    return pending ? (
      <SheetSection title={t("home.day.label")}>
        <StandingTimeline
          scale="day"
          compact
          pending
          items={[]}
          day={today}
          now={now}
          record={zone}
          label={t("home.day.label")}
        />
      </SheetSection>
    ) : null;
  }
  // A day with nothing on the clock draws no axis; its counts are words in the index.
  if (!drawsStrip(items, readDay, zone)) return null;
  return (
    <>
      <SheetSection title={t("home.day.label")}>
        <StandingTimeline
          scale="day"
          compact
          items={items}
          day={readDay}
          now={now}
          record={zone}
          label={t("home.day.label")}
        />
      </SheetSection>
      {brief && (
        <MeetingBriefDrawer
          activityId={brief.item.id}
          open={brief.open}
          onClose={() => setBrief({ item: brief.item, open: false })}
          meeting={{
            subject: itemTitle(brief.item, t, locale),
            participants: brief.item.room?.participants,
          }}
        />
      )}
    </>
  );
}
