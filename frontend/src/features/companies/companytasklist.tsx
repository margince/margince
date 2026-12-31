// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { useActivityGate, writableTarget } from "../../components/activitygate";
import type { OpenReceipt } from "../../components/citations";
import { LogActivityAction } from "../../components/logactivity.action";
import type { useTaskUpdate } from "../../components/taskwrite";
import { ActionGlyph } from "../../design-system/actionicons";
import { Button, EmptyState } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { ListTodo } from "../../design-system/icons";
import { Panel } from "../../design-system/panel";
import { SegmentedControl } from "../../design-system/segmentedcontrol";
import { sectionState } from "../../design-system/surfacestate";
import { WorkGroup } from "../../design-system/workrow";
import { formatNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useCanWrite } from "../../lib/capability";
import { useRowWords } from "../../lib/rowwords";
import { useViewerId } from "../../lib/session";
import type { Company, Company360View } from "./companies";
import type { SuggestionAction } from "./company360";
import { CompanyChanges } from "./companychanges";
import { CompanySuggestedSteps } from "./companysuggestedsteps";
import {
  nextDue,
  type OpenStep,
  sharedWithReader,
  TASK_GROUPS,
  type TaskGroup,
  taskGroupOf,
  taskRowTime,
} from "./companytask.groups";
import { useRowFocus } from "./companytask.rowfocus";
import { CompanyTaskSkeleton } from "./companytask.skeleton";
import { CompanyTaskRow } from "./companytaskrows";
import "./companytabs.css";

/** What the suggested steps hand back to the page to perform. */
export type SuggestedVerbs = Readonly<{
  onPrepareMeeting: (activityId: string) => void;
  onOpenRecord: (entityType: string, entityId: string) => void;
  onOpenReceipt: OpenReceipt;
  onOpenEmail: (activityId: string) => void;
  onPerform: (action: SuggestionAction) => void;
}>;

type TaskListProps = Readonly<{
  company: Company;
  /** Absent while the company's 360 loads, and when it failed. */
  view?: Company360View;
  failed: boolean;
  onOpenTask: (taskId: string) => void;
  update: ReturnType<typeof useTaskUpdate>;
}> &
  SuggestedVerbs;

/** The Tasks tab: what is due now, what Margince suggests, what can wait, what changed. */
export function CompanyTaskList({
  company,
  view,
  failed,
  onOpenTask,
  update,
  ...verbs
}: TaskListProps) {
  const t = useT();
  const { list, onFocus } = useRowFocus();
  const steps = view?.next_steps?.data ?? [];
  const state = view
    ? sectionState(view, "next_steps", Boolean(view.next_steps), steps.length)
    : undefined;
  const addTask = <AddTask company={company} />;
  const suggested = view && (
    <CompanySuggestedSteps
      companyId={company.id}
      view={view}
      onOpenTask={onOpenTask}
      {...verbs}
    />
  );
  return (
    <Panel
      title={t("co.next.title")}
      titleAction={state === "empty" ? undefined : addTask}
      className="co-tasklist"
    >
      {/* biome-ignore lint/a11y/noStaticElementInteractions: it notes which row holds focus, for the row that takes its place */}
      <div className="co-tasks" ref={list} tabIndex={-1} onFocus={onFocus}>
        {view && state === "ready" ? (
          <OpenTasks
            view={view}
            onOpenTask={onOpenTask}
            update={update}
            suggested={suggested}
          />
        ) : (
          <>
            {!view && !failed && <CompanyTaskSkeleton />}
            {(state === "unavailable" || (!view && failed)) && (
              <TasksFailed companyId={company.id} />
            )}
            {state === "withheld" && (
              <p className="co-tasks-line">{t("co.section.restricted")}</p>
            )}
            {state === "empty" && (
              <EmptyState glyph={ListTodo} action={addTask}>
                {t("tasks.noneOpen")}
              </EmptyState>
            )}
            {suggested}
          </>
        )}
        <CompanyChanges company={company} onOpenTask={onOpenTask} />
      </div>
    </Panel>
  );
}

function AddTask({ company }: Readonly<{ company: Company }>) {
  const activity = useActivityGate("company", writableTarget(company));
  if (activity.refusalKey) return null;
  return (
    <LogActivityAction
      entityType="company"
      entityId={company.id}
      askedKind="task"
      triggerIcon={<ActionGlyph action="create" />}
      disabled={activity.pending}
    />
  );
}

function TasksFailed({ companyId }: Readonly<{ companyId: string }>) {
  const t = useT();
  const client = useQueryClient();
  return (
    <div className="co-tasks-line">
      <ErrorLine
        actions={
          <Button
            onClick={() =>
              void client.refetchQueries({
                queryKey: ["company360", companyId],
              })
            }
          >
            {t("common.retry")}
          </Button>
        }
      >
        {t("tasks.loadFailed")}
      </ErrorLine>
    </div>
  );
}

const GROUP_HEADINGS: Readonly<Record<TaskGroup, MessageKey>> = {
  late: "tasks.group.late",
  today: "tasks.group.today",
  this_week: "worklist.dueGroup.this_week",
  later: "worklist.dueGroup.later",
  none: "worklist.dueGroup.none",
};

const NOW_GROUPS: readonly TaskGroup[] = ["late", "today"];
const WAITING_GROUPS = TASK_GROUPS.filter(
  (group) => !NOW_GROUPS.includes(group),
);

type Whose = "all" | "mine";

function OpenTasks({
  view,
  onOpenTask,
  update,
  suggested,
}: Readonly<{
  view: Company360View;
  onOpenTask: (taskId: string) => void;
  update: ReturnType<typeof useTaskUpdate>;
  suggested: ReactNode;
}>) {
  const t = useT();
  const words = useRowWords();
  const reader = useViewerId();
  const [whose, setWhose] = useState<Whose>("all");
  // The task's own permission, not the company's: its verbs change the task.
  const mayWrite = useCanWrite("activity", "update");
  const listed = view.next_steps?.data ?? [];
  const shared = sharedWithReader(listed, reader);
  const mine = shared && whose === "mine";
  const steps = mine
    ? listed.filter((step) => step.assignee_id === reader)
    : listed;
  const { as_of: asOf } = view;
  const drawn = (group: TaskGroup) => {
    const rows = steps.filter(
      (step) => taskGroupOf(step, asOf, words) === group,
    );
    return (
      rows.length > 0 && (
        <div key={group} className="co-task-group" data-group={group}>
          <WorkGroup headingSize="xsmall" heading={t(GROUP_HEADINGS[group])}>
            {rows.map((step) => (
              <CompanyTaskRow
                key={step.activity_id}
                step={step}
                companyId={view.company.id}
                asOf={asOf}
                onOpenTask={onOpenTask}
                update={mayWrite ? update : undefined}
              />
            ))}
          </WorkGroup>
        </div>
      )
    );
  };
  const now = NOW_GROUPS.map(drawn);
  return (
    <>
      {shared && (
        <div className="co-tasks-filter">
          <SegmentedControl
            options={["all", "mine"]}
            value={whose}
            onChange={setWhose}
            labels={{ all: t("list.viewAll"), mine: t("list.viewMine") }}
            label={t("tasks.whose")}
          />
        </div>
      )}
      {now.some(Boolean) ? now : <NothingToday steps={steps} asOf={asOf} />}
      {suggested}
      {WAITING_GROUPS.map(drawn)}
      <ShownOfTotal
        shown={listed.length}
        mine={mine}
        cut={view.next_steps?.page.has_more === true}
        total={view.next_steps?.page.total}
      />
    </>
  );
}

function NothingToday({
  steps,
  asOf,
}: Readonly<{ steps: readonly OpenStep[]; asOf: string }>) {
  const t = useT();
  const words = useRowWords();
  const next = nextDue(steps);
  const when = next && taskRowTime(next, asOf, words)?.text;
  return (
    <p className="co-tasks-line">
      {when ? t("tasks.noneTodayNext", { when }) : t("tasks.noneToday")}
    </p>
  );
}

// Only for a list the server cut. `shown` counts what it sent, so under Mine
// the sentence says that the reader's tasks come from those.
function ShownOfTotal({
  shown,
  mine,
  cut,
  total,
}: Readonly<{
  shown: number;
  mine: boolean;
  cut: boolean;
  total?: number | null;
}>) {
  const t = useT();
  const { locale } = useLocale();
  if (!cut || total === undefined || total === null || shown >= total) {
    return null;
  }
  return (
    <p className="co-tasks-line">
      {t(mine ? "tasks.mineOfTotal" : "tasks.shownOfTotal", {
        shown: formatNumber(shown, locale),
        total: formatNumber(total, locale),
      })}
    </p>
  );
}
