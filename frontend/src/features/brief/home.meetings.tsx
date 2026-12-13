// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import type { components } from "../../api/schema";
import { Panel } from "../../design-system/panel";
import { SurfaceState } from "../../design-system/surfacestate";
import { useNow } from "../../format/now";
import { useT } from "../../i18n";
import { MeetingBriefDrawer } from "./brief.deferred";
import { byStart, MeetingRow, started } from "./brief.schedule";
import { useSectionView } from "./home.currency";

type WorklistItem = components["schemas"]["WorklistItem"];

/**
 * Today's meetings, from the Home read. The next timed meeting says how soon it
 * starts and opens its brief; every title opens the meeting.
 */
export function HomeMeetings({
  items,
  section,
  read,
  onOpenMeeting,
}: Readonly<{
  items: readonly WorklistItem[];
  section: Parameters<typeof useSectionView>[0];
  read: Parameters<typeof useSectionView>[2];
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
      <Panel title={t("brief.panel.schedule")} flatHead>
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
