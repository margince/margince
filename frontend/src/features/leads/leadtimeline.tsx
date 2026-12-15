// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useLatestInboundRead } from "../../components/latestinbound";
import type { ReadingTone } from "../../design-system/readingtone";
import type { RecordTimeline } from "../../design-system/recordtimeline";
import type { TimelineEvent } from "../../design-system/standingtimeline";
import {
  StandingTimeline,
  StandingTimelinePanel,
} from "../../design-system/standingtimeline";
import { taskDueOnDay, taskDueZone } from "../../format/calendarday";
import { formatDayMonth } from "../../format/format.dates";
import { daysPast } from "../../format/lateness";
import { useLocale, useT } from "../../i18n";
import { useCompanyZone } from "../../lib/companyzone";
import { leadIdentityName } from "../../lib/leadname";
import { addedViaFor } from "../../lib/leadorigins";
import { useMemberName } from "../../lib/membernames";
import { activityMarks } from "../../lib/standingmarks";
import { useViewerZone } from "../../lib/viewerzone";
import type { Lead } from "./leads";
import type { ReadingContext } from "./leadstandingparts";
import { leadTimeline } from "./leadstandingtimeline";

/**
 * The lead's dated line: how it arrived, the first response, the last
 * messages each way and what it logged, on one axis. It heads the History tab
 * in a pane of its own, or runs `bare` across the Focus card's foot. It reads
 * the lead's unfiltered page, so a narrowing of the list under it never thins
 * the line.
 */
export function LeadHistoryTimeline({
  lead,
  thread,
  asOf,
  bare = false,
  gapTone,
}: Readonly<{
  lead: Lead;
  thread: RecordTimeline;
  asOf: string;
  bare?: boolean;
  // The status's tone, when the wait is what the status says.
  gapTone?: ReadingTone;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const companyZone = useCompanyZone();
  const markedBy = useMemberName(lead.first_response_marked_by).data;
  const ctx: ReadingContext = {
    t,
    locale,
    zone,
    record: companyZone,
    asOf,
    markedBy,
  };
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
  const Line = bare ? StandingTimeline : StandingTimelinePanel;
  return (
    <Line
      label={t("standing.timeline.label", {
        name: leadIdentityName(lead) || t("lead.unnamed"),
      })}
      asOf={asOf}
      record={zone}
      events={[...timeline.events, ...nextTaskEvent(lead, ctx)]}
      gap={timeline.gap && { ...timeline.gap, tone: gapTone }}
      history={thread}
      marks={activityMarks(thread.activities, ctx)}
    />
  );
}

// The open task the lead's step names, on its due day: overdue behind today,
// ahead of it otherwise. An undated task has no place on a dated line.
function nextTaskEvent(lead: Lead, ctx: ReadingContext): TimelineEvent[] {
  const { next_task_subject: subject, next_task_due_at: dueAt } = lead;
  if (!subject || !dueAt) {
    return [];
  }
  const due = taskDueOnDay(
    dueAt,
    lead.next_task_due_has_time,
    lead.next_task_due_intent,
    ctx.record,
  );
  const zone = taskDueZone(lead.next_task_due_has_time, ctx.zone, ctx.record);
  return [
    {
      key: "next-task",
      at: due,
      precision: "instant",
      title: subject,
      sub: ctx.t("co.next.due", {
        when: formatDayMonth(due, ctx.locale, zone),
      }),
      kind: daysPast(Date.parse(due), Date.parse(ctx.asOf)).late
        ? "late"
        : "ahead",
      noun: ctx.t("standing.timeline.stop.due"),
    },
  ];
}
