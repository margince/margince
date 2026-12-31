// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useEffect, useId, useRef, useState } from "react";
import type { components } from "../../api/schema";
import { MayBeDone } from "../../components/maybedone";
import { assignedRecord } from "../../components/recordassignments.queries";
import { RecordLinks } from "../../components/recordlinks";
import { SeatAvatar } from "../../components/seatavatar";
import { TaskCompleteCheck } from "../../components/taskactions";
import { TaskDueDatePick } from "../../components/taskduedatepick";
import { TaskHandOver } from "../../components/taskhandover";
import { TaskRowMenu } from "../../components/taskrowmenu";
import { TaskSnoozeMenu } from "../../components/tasksnoozemenu";
import { taskTypeMark } from "../../components/tasktype";
import type { useTaskUpdate } from "../../components/taskwrite";
import { TaskWriteFailure } from "../../components/taskwritefailure";
import { Button } from "../../design-system/atoms";
import { useFocusHandoff } from "../../design-system/focushandoff";
import { useTooltip } from "../../design-system/tooltip";
import { WorkRow } from "../../design-system/workrow";
import { useT } from "../../i18n";
import { taskWriteKeys } from "../../lib/activitykeys";
import { useRowWords } from "../../lib/rowwords";
import { useViewerId } from "../../lib/session";
import { taskTypeOf } from "../../lib/tasktype";
import { type OpenStep, taskRowTime } from "./companytask.groups";
import "./companytabs.css";

type ActivityLink = components["schemas"]["ActivityLink"];

export type CompanyTaskRowProps = Readonly<{
  step: OpenStep;
  companyId: string;
  asOf: string;
  onOpenTask: (taskId: string) => void;
  /** The tab's task write, absent for a reader who may not change tasks. */
  update?: ReturnType<typeof useTaskUpdate>;
}>;

/** One open task of a company, with what its reader may do to it. */
export function CompanyTaskRow(props: CompanyTaskRowProps) {
  const { step, asOf, onOpenTask, update } = props;
  const t = useT();
  const words = useRowWords();
  const [form, setForm] = useState<OpenForm>(null);
  const actions = useRef<HTMLSpanElement>(null);
  const snoozeId = useId();
  const holder = useOtherHolder(step);
  const { activity_id: id, subject, version } = step;
  return (
    <WorkRow
      rowKey={id}
      pick={
        update && (
          <TaskCompleteCheck
            activityId={id}
            subject={subject}
            version={version}
            update={update}
          />
        )
      }
      mark={taskTypeMark(
        taskTypeOf(step),
        t,
        step.overdue ? "danger" : undefined,
      )}
      title={subject}
      onOpen={() => onOpenTask(id)}
      detail={taskDetail(step)}
      time={taskRowTime(step, asOf, words)}
      untimed={update && <SetDate menuId={snoozeId} />}
      glyphActions
      actions={
        (holder || update) && (
          <>
            {holder && <HolderFace {...holder} />}
            {update && (
              <span className="co-task-verbs" ref={actions}>
                <TaskSnoozeMenu
                  triggerId={snoozeId}
                  task={{ ...step, id, version }}
                  update={update}
                  onPick={() => setForm("move")}
                />
                <TaskRowMenu
                  task={{ id, subject, assigneeId: step.assignee_id }}
                  refresh={taskWriteKeys("company", props.companyId)}
                  onHandOver={() => setForm("handOver")}
                  onOpen={() => onOpenTask(id)}
                />
              </span>
            )}
          </>
        )
      }
    >
      {update && (step.may_be_done || form || failedOn(update, id)) && (
        <div className="co-task-open">
          <RowQuestion step={step} companyId={props.companyId} />
          <TaskWriteFailure taskId={id} update={update} />
          {form && (
            <RowForm
              key={form}
              returnTo={() =>
                actions.current?.querySelector<HTMLElement>(
                  form === "move" ? FIRST_MENU : LAST_MENU,
                ) ?? null
              }
            >
              <OpenedForm
                {...props}
                update={update}
                form={form}
                onClose={() => setForm(null)}
              />
            </RowForm>
          )}
        </div>
      )}
    </WorkRow>
  );
}

type OpenForm = "move" | "handOver" | null;

const FIRST_MENU = ".overflow-menu:first-child > button";
const LAST_MENU = ".overflow-menu:last-child > button";

const failedOn = (update: ReturnType<typeof useTaskUpdate>, id: string) =>
  update.isError && update.variables?.id === id;

function RowQuestion({
  step,
  companyId,
}: Pick<CompanyTaskRowProps, "step" | "companyId">) {
  return (
    <MayBeDone
      question={step.may_be_done}
      task={{ id: step.activity_id, version: step.version, canComplete: true }}
      refresh={[...taskWriteKeys("company", companyId), ["worklist"]]}
    />
  );
}

// The form opens under the row, so focus goes in with it and back to the menu
// that opened it.
function RowForm({
  returnTo,
  children,
}: Readonly<{ returnTo: () => HTMLElement | null; children: ReactNode }>) {
  const form = useRef<HTMLDivElement>(null);
  useFocusHandoff(form, returnTo);
  useEffect(() => {
    form.current?.querySelector<HTMLElement>("input, button")?.focus();
  }, []);
  return <div ref={form}>{children}</div>;
}

function OpenedForm({
  step,
  companyId,
  update,
  form,
  onClose,
}: Pick<CompanyTaskRowProps, "step" | "companyId"> &
  Readonly<{
    update: ReturnType<typeof useTaskUpdate>;
    form: Exclude<OpenForm, null>;
    onClose: () => void;
  }>) {
  const t = useT();
  if (form === "handOver") {
    return (
      <TaskHandOver
        task={{
          id: step.activity_id,
          version: step.version,
          assigneeId: step.assignee_id,
        }}
        records={[
          ...assignedRecord("deal", step.linked_deal_id ?? undefined),
          ...assignedRecord("contact", step.linked_contact_id ?? undefined),
          ...assignedRecord("company", companyId),
        ]}
        onClose={onClose}
      />
    );
  }
  return (
    <div className="co-task-move">
      <TaskDueDatePick
        activityId={step.activity_id}
        version={step.version}
        dueAt={step.due_at}
        dueHasTime={step.due_has_time}
        dueIntent={step.due_intent}
        update={update}
        onMoved={onClose}
      />
      <Button variant="ghost" onClick={onClose}>
        {t("create.cancel")}
      </Button>
    </div>
  );
}

type Holder = Readonly<{ id: string; name: string }>;

/** Who holds the task, where that is a colleague the server names. */
function useOtherHolder(step: OpenStep): Holder | undefined {
  const reader = useViewerId();
  const { assignee_id: id, assignee_name: name } = step;
  return id && name && reader && id !== reader ? { id, name } : undefined;
}

function HolderFace({ id, name }: Holder) {
  const { ref, trigger, tip } = useTooltip<HTMLSpanElement>(name);
  return (
    <span
      ref={ref}
      className="co-task-holder"
      role="img"
      aria-label={name}
      {...trigger}
    >
      <SeatAvatar id={id} name={name} />
      {tip}
    </span>
  );
}

// A label, so the words open the menu and the row keeps one tab stop for it.
function SetDate({ menuId }: Readonly<{ menuId: string }>) {
  const t = useT();
  return (
    <label className="co-task-set-date" htmlFor={menuId}>
      {t("tasks.setDate")}
    </label>
  );
}

// Who or what the task is about, then why it is on the list.
function taskDetail(step: OpenStep): ReactNode {
  const links: ActivityLink[] = [];
  if (step.linked_contact_id) {
    links.push({ entity_type: "contact", entity_id: step.linked_contact_id });
  }
  if (step.linked_deal_id) {
    links.push({ entity_type: "deal", entity_id: step.linked_deal_id });
  }
  const why = leadParagraph(step.body);
  if (links.length === 0) return why;
  return (
    <>
      <span className="co-task-about">
        <RecordLinks links={links} marked />
      </span>
      {why && <span className="co-task-why">{why}</span>}
    </>
  );
}

// The task's own words up to their first blank line. The rest is the task
// window's to show.
function leadParagraph(body: string | null | undefined): string {
  return (body ?? "").trim().split(/\n\s*\n/)[0] ?? "";
}
