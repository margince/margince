// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { AppLink } from "../design-system/applink";
import { formatActivityWhen } from "../format/activitywhen";
import { useLocale, useT } from "../i18n";
import { taskContactId } from "../lib/taskcontact";
import { useViewerZone } from "../lib/viewerzone";
import { type BriefedRecord, meetingBriefHref } from "../lib/worklistcopy";
import { TaskAssignee } from "./taskassignee";
import { FIRST_MEETING_PREP } from "./taskorigin";

type Activity = components["schemas"]["Activity"];

/** A first meeting's preparation task opens that meeting's brief. */
export function MeetingBriefLink({ task }: Readonly<{ task: Activity }>) {
  const t = useT();
  const record = briefedRecord(task);
  const meeting = task.source_activity_id;
  if (task.source_system !== FIRST_MEETING_PREP || !record || !meeting) {
    return null;
  }
  return (
    <p className="t-body">
      <AppLink href={meetingBriefHref(record, meeting)}>
        {t("deal360.openBrief")}
      </AppLink>
    </p>
  );
}

/** The guest a preparation task is filed under: their contact, else their lead. */
function briefedRecord(task: Activity): BriefedRecord | undefined {
  const contact = taskContactId(task);
  if (contact) {
    return { kind: "contact", id: contact };
  }
  const lead = task.links?.find((link) => link.entity_type === "lead");
  return lead ? { kind: "lead", id: lead.entity_id } : undefined;
}

/** When the task was logged and who holds it, as the pane's last line. */
export function TaskDetailFootnote({ task }: Readonly<{ task: Activity }>) {
  const t = useT();
  const { locale } = useLocale();
  const readerZone = useViewerZone();
  return (
    <p className="t-caption task-detail-foot">
      <span>
        {t("tasks.logged")}{" "}
        {formatActivityWhen(
          task.occurred_at,
          task.occurred_precision,
          locale,
          readerZone,
        )}
      </span>
      {/* A held task names its holder after a label, as Logged names its
          time; an unheld one reads Unassigned alone. */}
      {task.assignee_id ? (
        <span>
          {t("tasks.heldBy")} <TaskAssignee id={task.assignee_id} />
        </span>
      ) : (
        <TaskAssignee id={task.assignee_id} />
      )}
    </p>
  );
}
