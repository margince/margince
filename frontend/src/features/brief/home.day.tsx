// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import type { components } from "../../api/schema";
import { SheetSection } from "../../design-system/sheetsection";
import { StandingTimeline } from "../../design-system/standingtimeline";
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

export function HomeDay({
  data,
  pending,
}: Readonly<{ data: HomeDeals | undefined; pending: boolean }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const when = useWhen();
  const now = useNow(60_000);
  const today = dayInZone(now, zone);
  const readDay = data ? dayInZone(Date.parse(data.as_of), zone) : today;
  const queryClient = useQueryClient();
  // A tab left open past midnight holds yesterday's plan until Home reads again.
  useEffect(() => {
    if (readDay !== today) {
      void queryClient.invalidateQueries({ queryKey: homeDealsKey });
    }
  }, [readDay, today, queryClient]);
  // Kept after closing, so the brief plays its exit under its own title.
  const [brief, setBrief] = useState<Readonly<{
    item: WorklistItem;
    open: boolean;
  }> | null>(null);
  const items = useMemo(() => {
    if (!data) return [];
    const doors: DayDoors = {
      meeting: (item) => setBrief({ item, open: true }),
      queue: (key, tool) => openWithTool(() => openQueue(key), tool),
    };
    return dayMarks(
      data,
      { t, locale, zone, now, otherWhen: (item) => when(item, now) },
      doors,
    );
  }, [data, t, locale, zone, now, when]);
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
  // An empty day draws no axis; the lead says that nothing is planned.
  if (items.length === 0) return null;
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
