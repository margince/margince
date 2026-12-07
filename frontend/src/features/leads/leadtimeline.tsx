// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useLatestInboundRead } from "../../components/latestinbound";
import type { RecordTimeline } from "../../design-system/recordtimeline";
import { StandingTimelinePanel } from "../../design-system/standingtimeline";
import { useLocale, useT } from "../../i18n";
import { leadIdentityName } from "../../lib/leadname";
import { addedViaFor } from "../../lib/leadorigins";
import { useMemberName } from "../../lib/membernames";
import { activityMarks } from "../../lib/standingmarks";
import { useViewerZone } from "../../lib/viewerzone";
import type { Lead } from "./leads";
import type { ReadingContext } from "./leadstandingparts";
import { leadTimeline } from "./leadstandingtimeline";

/**
 * The lead's dated line at the head of its History tab: how it arrived, the
 * first response, the last messages each way and what it logged, on one axis.
 * It reads the lead's unfiltered page, so a narrowing of the list under it
 * never thins the line.
 */
export function LeadHistoryTimeline({
  lead,
  thread,
  asOf,
}: Readonly<{ lead: Lead; thread: RecordTimeline; asOf: string }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const markedBy = useMemberName(lead.first_response_marked_by).data;
  const ctx: ReadingContext = { t, locale, zone, record: zone, asOf, markedBy };
  const lastMessages = useLatestInboundRead("lead", lead.id).data;
  const timeline = leadTimeline(
    lead,
    thread.activities,
    {
      inbound: lastMessages?.last_inbound,
      outbound: lastMessages?.last_outbound,
    },
    addedViaFor(lead, t),
    ctx,
  );
  return (
    <StandingTimelinePanel
      label={t("standing.timeline.label", {
        name: leadIdentityName(lead) || t("lead.unnamed"),
      })}
      asOf={asOf}
      record={zone}
      events={timeline.events}
      gap={timeline.gap}
      history={thread}
      marks={activityMarks(thread.activities, ctx)}
    />
  );
}
