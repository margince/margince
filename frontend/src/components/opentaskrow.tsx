// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../api/schema";
import { OverviewRow } from "../design-system/overviewcard";
import { StatusBadge } from "../design-system/statusbadge";
import { taskDueOnDay } from "../format/calendarday";
import { formatNumber } from "../format/format";
import { formatDueCompact } from "../format/format.dates";
import { daysPast } from "../format/lateness";
import { useLocale, usePlural, useT } from "../i18n";
import { useTaskDueClocks } from "../lib/companyzone";
import { displayedSubject, subjectByMargince } from "../lib/systemdisplay";
import { type DatedTask, taskStanding } from "../lib/taskstanding";
import { TaskCompleteCheck, type useTaskUpdate } from "./taskactions";
import { taskLine, useTaskHolder } from "./taskassignee";

// One open task as a row of a record's Overview card: the tick, who holds it,
// when it is due, and where it stands. The company and contact pages both
// draw their open tasks with it.

type TaskUpdate = ReturnType<typeof useTaskUpdate>;

/** The fields a row reads, whichever record's read the task came from. */
export type OpenTask = DatedTask &
  Readonly<{
    id: string;
    subject: string;
    due_has_time?: boolean;
    due_intent?: components["schemas"]["IntentTime"];
    assignee_id?: string | null;
    assignee_name?: string | null;
    version?: number;
    // Whether this reader may complete it. A box that cannot be ticked is
    // worse than none, so a task they may not change draws no tick.
    writable: boolean;
    // Margince wrote the subject, so it reads in its voice.
    voice?: boolean;
  }>;

// A task from an activity list as a row reads it. Late by the same measure as
// the "+N tasks" peek beside a record's Next bar.
export function openTaskOf(
  task: components["schemas"]["Activity"],
  asOf: string,
  untitled: string,
  companyZone: string,
): OpenTask {
  return {
    id: task.id,
    subject: displayedSubject(task) ?? untitled,
    voice: subjectByMargince(task),
    due_at: task.due_at,
    due_has_time: task.due_has_time,
    due_intent: task.due_intent,
    overdue: task.due_at
      ? daysPast(
          Date.parse(
            taskDueOnDay(
              task.due_at,
              task.due_has_time,
              task.due_intent,
              companyZone,
            ),
          ),
          Date.parse(asOf),
        ).late
      : false,
    assignee_id: task.assignee_id,
    version: task.version,
    writable: task.writable === true,
  };
}

export function OpenTaskRow({
  task,
  asOf,
  taskUpdate,
  title,
  forName,
  id,
  note,
}: Readonly<{
  task: OpenTask;
  asOf: string;
  // The tick's write. Absent draws no tick.
  taskUpdate?: TaskUpdate;
  // The title as the caller draws it, a link to the task for one; the subject
  // as text when absent.
  title?: ReactNode;
  // The record the task is for, where the card spans more than one.
  forName?: string;
  // The row's address on the page; see OverviewRow.
  id?: string;
  // What the caller adds under the row's own line, such as the words the task
  // was read from.
  note?: ReactNode;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const { print } = useTaskDueClocks()(task.due_has_time, task.due_intent);
  const holder = useTaskHolder(task.assignee_id, task.assignee_name);
  const sub = taskLine([
    holder,
    task.due_at &&
      t("co.next.due", {
        when: formatDueCompact(
          task.due_at,
          task.due_has_time,
          locale,
          print,
          task.due_intent,
        ),
      }),
    forName && t("co.overview.for", { name: forName }),
  ]);
  return (
    <OverviewRow
      id={id}
      lead={
        taskUpdate &&
        task.writable && (
          <TaskCompleteCheck
            activityId={task.id}
            subject={task.subject}
            version={task.version}
            update={taskUpdate}
          />
        )
      }
      title={
        title ??
        (task.voice ? (
          <span className="t-voice">{task.subject}</span>
        ) : (
          task.subject
        ))
      }
      sub={
        note ? (
          <>
            {sub}
            {note}
          </>
        ) : (
          sub
        )
      }
      right={<TaskStandingMark task={task} asOf={asOf} />}
    />
  );
}

/** Where a task stands, as the right end of its row: a pill while it is late
 *  or close, "No date" when it has none. Further out it adds nothing, because
 *  the row's own line already says the day it is due. */
export function TaskStandingMark({
  task,
  asOf,
}: Readonly<{ task: DatedTask; asOf: string }>): ReactNode {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const { day } = useTaskDueClocks()(task.due_has_time, task.due_intent);
  const standing = taskStanding(task, asOf, day);
  switch (standing.kind) {
    case "late":
      return (
        <StatusBadge
          kind="failure"
          label={
            standing.days === undefined
              ? t("co.next.overdue")
              : plural("co.next.daysLate", standing.days, {
                  days: formatNumber(standing.days, locale),
                })
          }
        />
      );
    case "today":
      return <StatusBadge kind="attention" label={t("co.next.dueToday")} />;
    case "soon":
      return (
        <StatusBadge
          kind="attention"
          label={plural("co.next.inDays", standing.days, {
            days: formatNumber(standing.days, locale),
          })}
        />
      );
    case "later":
      return null;
    case "undated":
      return t("co.overview.noDate");
  }
}
