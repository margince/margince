// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ChevronDown } from "lucide-react";
import { type ReactNode, type RefObject, useState } from "react";
import type { components } from "../api/schema";
import { Button, OverflowMenu } from "../design-system/atoms";
import { Heading } from "../design-system/heading";
import { MenuGroup } from "../design-system/overflowmenu";
import { Voice } from "../design-system/voice";
import { taskDueOnDay } from "../format/calendarday";
import { formatNumber } from "../format/format";
import { useNow } from "../format/now";
import { useLocale, usePlural, useT } from "../i18n";
import { useTaskDueClocks } from "../lib/companyzone";
import { recordEnabled, useHiddenCoreFeatures } from "../lib/corefeatures";
import { taskTypeLabel, taskTypeOf } from "../lib/tasktype";
import { isWebsiteInquiryTask } from "../lib/websiteinquiries";
import { mostSpecificFirst, RecordLinkChips } from "./recordlinks";
import { useTaskDueWords } from "./taskdetailmeta";
import { type TaskContactMode, useTaskDetailSteps } from "./taskdetailsteps";
import { TaskDetailTitle } from "./taskdetailtext";
import { TaskDueDatePick } from "./taskduedatepick";
import { TaskNextStepsPending } from "./tasknextsteps";
import { TaskQuickActions } from "./taskquickactions";
import { TaskReminderLines, useRemindsReader } from "./taskreminder";
import type { useTaskUpdate } from "./taskwrite";
import "./taskdetail.home.css";

type Activity = components["schemas"]["Activity"];

/** What Home's queue already says about the task, so the detail reads alike. */
export type TaskHomeLook = Readonly<{
  title?: Readonly<{ text: string; voice: boolean }>;
  /** The queue's words for the deadline, and the deadline they were said of. */
  when?: Readonly<{ text?: string; urgent: boolean; at?: string | null }>;
  /** One or two sentences: what changed last, and what to do about it. */
  story?: ReactNode;
  /** Why it is on the list, past what the story says. */
  why?: ReactNode;
  /** The records the explanation rests on, each once. */
  sources?: ReactNode;
  sourceCount?: number;
}>;

/** The links shown before "more": the contact and the record it is filed on. */
const FIRST_LINKS = 2;

/** The kind of work and its deadline, the step as the queue names it, and whom it is with. */
export function TaskHomeHead({
  task,
  look,
  titleId,
}: Readonly<{
  task: Activity | undefined;
  look: TaskHomeLook;
  titleId?: string;
}>) {
  return (
    <>
      {task && <TaskHomeLine task={task} when={look.when} />}
      <Heading
        size="medium"
        as="h2"
        id={titleId}
        tabIndex={-1}
        className="task-home-title"
      >
        {look.title?.voice ? (
          <Voice as="span" size="task">
            {look.title.text}
          </Voice>
        ) : (
          (look.title?.text ?? <TaskDetailTitle task={task} voiceSize="task" />)
        )}
      </Heading>
      {task?.links && task.links.length > 0 && (
        <TaskHomeLinks links={task.links} />
      )}
    </>
  );
}

/** Once Move changes the deadline, the queue's words are old until Home reads again. */
function queueWordsHold(
  when: NonNullable<TaskHomeLook["when"]>,
  dueAt: string | null | undefined,
) {
  if (when.at === undefined || (when.at ?? null) === (dueAt ?? null))
    return true;
  return Date.parse(when.at ?? "") === Date.parse(dueAt ?? "");
}

/** Whether the task's deadline has passed; a dated one ends on the day its clock names. */
function taskLate(task: Activity, dayZone: string, now: number) {
  if (!task.due_at) return false;
  const due = taskDueOnDay(
    task.due_at,
    task.due_has_time,
    task.due_intent,
    dayZone,
  );
  return Date.parse(due) < now;
}

/** The task's kind on the left; on the right whether it is done, else when it is due. */
function TaskHomeLine({
  task,
  when,
}: Readonly<{ task: Activity; when: TaskHomeLook["when"] }>) {
  const t = useT();
  const due = useTaskDueWords(task);
  const now = useNow(60_000);
  const { day } = useTaskDueClocks()(task.due_has_time, task.due_intent);
  const queued = when && queueWordsHold(when, task.due_at) ? when : undefined;
  const status = task.is_done ? t("tasks.isDone") : (queued?.text ?? due);
  const late = queued ? queued.urgent : taskLate(task, day, now);
  return (
    <p className="task-home-line">
      <span>{t(taskTypeLabel(taskTypeOf(task)))}</span>
      {status && (
        <span
          className="task-home-when t-num"
          data-urgent={(!task.is_done && late) || undefined}
        >
          {status}
        </span>
      )}
    </p>
  );
}

function TaskHomeLinks({
  links,
}: Readonly<{ links: NonNullable<Activity["links"]> }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const [all, setAll] = useState(false);
  const hidden = useHiddenCoreFeatures();
  // Counted after the records this reader cannot open are left out, so "more"
  // never promises a chip that would not draw.
  const ordered = mostSpecificFirst(links).filter((link) =>
    recordEnabled(link.entity_type, hidden),
  );
  const waiting = all ? 0 : Math.max(0, ordered.length - FIRST_LINKS);
  if (ordered.length === 0) return null;
  return (
    <div className="task-home-links">
      <RecordLinkChips
        links={waiting ? ordered.slice(0, FIRST_LINKS) : ordered}
      />
      {waiting > 0 && (
        <Button variant="link" onClick={() => setAll(true)}>
          {plural("tasks.moreLinks", waiting, {
            count: formatNumber(waiting, locale),
          })}
        </Button>
      )}
    </div>
  );
}

/**
 * One filled verb: the type's own step, else Done. Done steps back beside a
 * step, and More holds the rest: log, the other ways, move, snooze, remind.
 */
export function TaskHomeVerbs({
  contactMode,
  task,
  canAct,
  update,
  own,
  onLog,
}: Readonly<{
  contactMode?: TaskContactMode;
  task: Activity;
  canAct: boolean;
  update: ReturnType<typeof useTaskUpdate>;
  own: RefObject<HTMLSpanElement | null>;
  onLog: () => void;
}>) {
  const t = useT();
  const next = useTaskDetailSteps(task, contactMode);
  const reminds = useRemindsReader(task.assignee_id);
  const [moving, setMoving] = useState(false);
  if (!canAct && next.steps === null && !next.others) return null;
  return (
    <>
      <div className="task-home-verbs">
        {canAct && next.pending && <TaskNextStepsPending />}
        {next.steps}
        {canAct && (
          <span ref={own} className="task-detail-own">
            <TaskQuickActions
              showComplete={!next.pending}
              completeLabel={
                isWebsiteInquiryTask(task)
                  ? t("inquiry.markHandled")
                  : undefined
              }
              activityId={task.id}
              version={task.version}
              update={update}
              quiet={next.fills}
            />
          </span>
        )}
        <OverflowMenu
          label={t("tasks.more")}
          text={t("tasks.more")}
          face="button"
          icon={<ChevronDown aria-hidden="true" />}
          glyphs="action"
        >
          <MenuGroup>
            {canAct && (
              <Button action="logActivity" onClick={onLog}>
                {t("tasks.log.action")}
              </Button>
            )}
          </MenuGroup>
          <MenuGroup>{next.others}</MenuGroup>
          {canAct && (
            <TaskHomeDueLines
              task={task}
              update={update}
              onMove={() => setMoving(true)}
            />
          )}
          {canAct && reminds && (
            <MenuGroup>
              <TaskReminderLines task={task} update={update} />
            </MenuGroup>
          )}
        </OverflowMenu>
      </div>
      {moving && (
        <div className="task-home-move">
          <TaskDueDatePick
            activityId={task.id}
            version={task.version}
            dueAt={task.due_at}
            dueHasTime={task.due_has_time}
            dueIntent={task.due_intent}
            update={update}
            onMoved={() => setMoving(false)}
          />
          <Button variant="ghost" onClick={() => setMoving(false)}>
            {t("create.cancel")}
          </Button>
        </div>
      )}
    </>
  );
}

/** Move opens the day under the verbs; a dated task also snoozes from here. */
function TaskHomeDueLines({
  task,
  update,
  onMove,
}: Readonly<{
  task: Activity;
  update: ReturnType<typeof useTaskUpdate>;
  onMove: () => void;
}>) {
  const t = useT();
  return (
    <MenuGroup>
      <Button action="later" onClick={onMove}>
        {t("tasks.move")}
      </Button>
      {task.due_at && (
        <TaskQuickActions
          showComplete={false}
          activityId={task.id}
          version={task.version}
          dueAt={task.due_at}
          dueHasTime={task.due_has_time}
          dueIntent={task.due_intent}
          update={update}
        />
      )}
    </MenuGroup>
  );
}
