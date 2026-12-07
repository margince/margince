// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useRecordTimeline } from "../../design-system/recordtimeline";
import { StandingTimelinePanel } from "../../design-system/standingtimeline";
import { useLocale, usePlural, useT } from "../../i18n";
import { useCompanyZone } from "../../lib/companyzone";
import { activityMarks } from "../../lib/standingmarks";
import { useViewerZone } from "../../lib/viewerzone";
import type { Project360 } from "./projectsections";
import { projectEvents, projectGap } from "./projectstanding.words";

/**
 * The project's dated line at the head of its history: opened, signed, won,
 * the tasks due, the last update and the target end on one axis, with the
 * logged items on it. The 360's page seeds it; a wider zoom pages older rows.
 */
export function ProjectHistoryTimeline({
  view,
}: Readonly<{ view: Project360 }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const ctx = { t, plural, locale, zone, companyZone: useCompanyZone() };
  const history = useRecordTimeline("project", view.project.id, {
    firstPage: view.activities,
    enabled: Boolean(view.activities),
  });
  return (
    <StandingTimelinePanel
      label={t("standing.timeline.label", { name: view.project.name })}
      asOf={view.as_of}
      record={zone}
      gap={projectGap(view, ctx)}
      events={projectEvents(view, ctx)}
      history={history}
      marks={activityMarks(history.activities, {
        ...ctx,
        record: zone,
        asOf: view.as_of,
      })}
    />
  );
}
