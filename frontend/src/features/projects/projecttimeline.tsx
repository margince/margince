// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useRecordTimeline } from "../../design-system/recordtimeline";
import {
  StandingTimeline,
  StandingTimelinePanel,
} from "../../design-system/standingtimeline";
import { useLocale, usePlural, useT } from "../../i18n";
import { useCompanyZone } from "../../lib/companyzone";
import { activityMarks } from "../../lib/standingmarks";
import { useViewerZone } from "../../lib/viewerzone";
import type { Project360 } from "./projectsections";
import { phaseName, projectEvents, projectGap } from "./projectstanding.words";

/**
 * The project's dated line at the head of its history. Opened, signed, won,
 * the tasks due, the last update and the target end share one axis. The axis
 * is cut into phases and carries the logged items. It heads the history in its own
 * pane, or runs `bare` across the Focus card's foot.
 */
export function ProjectHistoryTimeline({
  view,
  onOpenHistory,
  bare = false,
}: Readonly<{
  view: Project360;
  // Where a logged item on the line leads, when the page has a history to open.
  onOpenHistory?: () => void;
  bare?: boolean;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const ctx = { t, plural, locale, zone, companyZone: useCompanyZone() };
  const history = useRecordTimeline("project", view.project.id, {
    firstPage: view.activities,
    enabled: Boolean(view.activities),
  });
  // The project's line keys its start, due tasks and target end by these words,
  // so each stop can be named by what it is.
  const nouns: Readonly<Record<string, string>> = {
    opened: t("standing.timeline.stop.started"),
    task: t("standing.timeline.stop.due"),
    end: t("standing.timeline.stop.targetEnd"),
  };
  const Line = bare ? StandingTimeline : StandingTimelinePanel;
  return (
    <Line
      label={t("standing.timeline.label", { name: view.project.name })}
      asOf={view.as_of}
      record={zone}
      gap={projectGap(view, ctx)}
      events={projectEvents(view, ctx).map((event) => ({
        ...event,
        noun: nouns[event.key.split("-")[0] ?? ""],
      }))}
      stretches={(view.phase_history?.data ?? []).map((visit) => ({
        key: visit.id,
        from: visit.changed_at,
        name: phaseName(visit.to_phase, t),
      }))}
      history={history}
      marks={activityMarks(history.activities, {
        ...ctx,
        record: zone,
        asOf: view.as_of,
        onOpen: onOpenHistory,
      })}
    />
  );
}
