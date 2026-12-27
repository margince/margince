// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { Eyebrow } from "../design-system/eyebrow";
import { ProvenanceTag } from "../design-system/provenance";
import { provenanceOf } from "../design-system/provenanceof";
import { SourceEvidence } from "../design-system/sourceevidence";
import { formatNumber } from "../format/format";
import { useLocale, useT } from "../i18n";
import type { SourceOpenerFor } from "../lib/opensource";
import { type TaskHomeLook, useTaskHasRecord } from "./taskdetail.home";
import { MeetingBriefLink, TaskDetailFootnote } from "./taskdetailfoot";
import { TaskDetailReading } from "./taskdetailtext";
import { taskOriginKey } from "./taskorigin";
import { WorkDetailFold } from "./workdetail";

type Activity = components["schemas"]["Activity"];

/**
 * What the face of the pane leaves out: why the task is on the list and who
 * made it. Then come its records, its note, and when it was logged.
 */
export function TaskHomeFold({
  task,
  look,
  openerFor,
}: Readonly<{
  task: Activity;
  look: TaskHomeLook;
  openerFor: SourceOpenerFor;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const headed = useTaskHasRecord(task, look);
  const origin = taskOriginKey(task);
  const agent = provenanceOf(task.captured_by);
  const count = (look.sourceCount ?? 0) + (task.source_activity_id ? 1 : 0);
  return (
    <WorkDetailFold>
      {!look.print && look.reasons}
      {/* Without a record the story is already the bubble under the title. */}
      {!look.print && headed && look.story}
      {look.why}
      {origin ? (
        <p className="t-caption">{t(origin)}</p>
      ) : (
        agent.kind === "agent" && <ProvenanceTag provenance={agent} />
      )}
      {(count > 0 || task.body) && (
        <section className="task-home-sources">
          <Eyebrow as="h3" size="xsmall">
            {t("worklist.why.sources")}
            {count > 0 && (
              <span className="t-num"> {formatNumber(count, locale)}</span>
            )}
          </Eyebrow>
          {look.sources}
          {task.body && <TaskDetailReading task={task} />}
          {task.source_activity_id && (
            <SourceEvidence
              activityId={task.source_activity_id}
              openerFor={openerFor}
            />
          )}
        </section>
      )}
      <MeetingBriefLink task={task} />
      <TaskDetailFootnote task={task} />
    </WorkDetailFold>
  );
}
