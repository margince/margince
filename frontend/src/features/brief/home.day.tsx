// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useMemo, useRef, useState } from "react";
import type { components } from "../../api/schema";
import { openWithTool } from "../../components/homedealaction";
import { StandingTimeline } from "../../design-system/standingtimeline";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import type { HomeDeals } from "../../lib/homedeals";
import { useUrlParams } from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import { itemTitle } from "../../lib/worklistcopy";
import { drawerOpen } from "../../lib/worklistrouting";
import { MeetingBriefDrawer } from "./brief.deferred";
import { openQueue } from "./brief.queue";
import { type DayDoors, dayMarks } from "./home.daymarks";
import { useWhen } from "./home.otherdue";

type WorklistItem = components["schemas"]["WorklistItem"];

// A card's door unmounts with its card. The drawer it opened hands focus back
// to the card's chip, which names the card in aria-describedby.
function chipOf(door: Element | null): HTMLElement | null {
  const card = door?.closest("[popover]");
  if (!card?.id) return null;
  const chip = document.querySelector(`[aria-describedby="${card.id}"]`);
  return chip instanceof HTMLElement ? chip : null;
}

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
  const opener = useRef<HTMLElement | null>(null);
  const items = useMemo(() => {
    if (!data) return [];
    const doors: DayDoors = {
      meeting: (item) => {
        opener.current = chipOf(document.activeElement);
        setBrief({ item, open: true });
      },
      queue: (key, tool) => {
        opener.current = chipOf(document.activeElement);
        openWithTool(() => openQueue(key), tool);
      },
    };
    return dayMarks(
      data,
      { t, locale, zone, now, otherWhen: (item) => when(item, now) },
      doors,
    );
  }, [data, t, locale, zone, now, when]);
  const [params] = useUrlParams();
  const queueOpen = drawerOpen(params);
  useEffect(() => {
    if (queueOpen || brief?.open) return;
    opener.current?.focus();
    opener.current = null;
  }, [queueOpen, brief?.open]);
  if (!data) {
    return pending ? (
      <div className="home-day-wait" aria-hidden="true" />
    ) : null;
  }
  return (
    <>
      <StandingTimeline
        scale="day"
        items={items}
        asOf={data.as_of}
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
