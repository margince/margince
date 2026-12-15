// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMemo, useState } from "react";
import type { components } from "../../api/schema";
import { openWithTool } from "../../components/homedealaction";
import { StandingTimeline } from "../../design-system/standingtimeline";
import { useNow } from "../../format/now";
import { dayInZone } from "../../format/timezone";
import { useLocale, useT } from "../../i18n";
import type { HomeDeals } from "../../lib/homedeals";
import { useViewerZone } from "../../lib/viewerzone";
import { itemTitle } from "../../lib/worklistcopy";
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
      <StandingTimeline
        scale="day"
        pending
        items={[]}
        day={dayInZone(now, zone)}
        now={now}
        record={zone}
        label={t("home.day.label")}
      />
    ) : null;
  }
  return (
    <>
      <StandingTimeline
        scale="day"
        items={items}
        day={dayInZone(Date.parse(data.as_of), zone)}
        now={now}
        record={zone}
        label={t("home.day.label")}
        empty={t("home.day.empty")}
      />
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
