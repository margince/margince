// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type ComponentProps,
  type ReactNode,
  type RefObject,
  useState,
} from "react";
import type { components } from "../api/schema";
import { AppLink } from "../design-system/applink";
import { Button, OverflowMenu } from "../design-system/atoms";
import { type Fact, FactList } from "../design-system/factlist";
import { ChevronDown } from "../design-system/icons";
import { MenuGroup } from "../design-system/overflowmenu";
import { Voice } from "../design-system/voice";
import { VoiceBlock } from "../design-system/voiceblock";
import { taskDueOnDay } from "../format/calendarday";
import { formatNumber } from "../format/format";
import { useNow } from "../format/now";
import { useLocale, usePlural, useT } from "../i18n";
import { useTaskDueClocks } from "../lib/companyzone";
import { recordEnabled, useHiddenCoreFeatures } from "../lib/corefeatures";
import { useViewerId } from "../lib/session";
import { taskTypeLabel, taskTypeOf } from "../lib/tasktype";
import { isWebsiteInquiryTask } from "../lib/websiteinquiries";
import { subjectHref } from "../lib/worklistcopy";
import { EntityRef } from "./entityref";
import { HOLDER_REVIEW } from "./heldconversation";
import { mostSpecificFirst, RecordLinkChips } from "./recordlinks";
import { TaskAssignee } from "./taskassignee";
import { useTaskDueWords } from "./taskdetailmeta";
import { type TaskContactMode, useTaskDetailSteps } from "./taskdetailsteps";
import { TaskSubject } from "./taskdetailtext";
import { TaskDueDatePick } from "./taskduedatepick";
import { TaskNextStepsPending } from "./tasknextsteps";
import { TaskQuickActions } from "./taskquickactions";
import { TaskReminderLines, useRemindsReader } from "./taskreminder";
import type { useTaskUpdate } from "./taskwrite";
import {
  WorkDetailDue,
  WorkDetailFacts,
  WorkDetailHead,
  WorkDetailVerbs,
  type WorkDue,
} from "./workdetail";
import "./taskdetail.home.css";

type Activity = components["schemas"]["Activity"];

type Subject = components["schemas"]["AttentionSubject"];

/** What Home's queue already says about the task, so the detail reads alike. */
export type TaskHomeLook = Readonly<{
  /** Home's paper: the task's words are the title, and the story and the reasons stay in sight. */
  print?: boolean;
  title?: ReactNode;
  /** The queue's words for the deadline, and the deadline they were said of. */
  when?: Readonly<{ text?: string; urgent: boolean; at?: string | null }>;
  /** The record the row names, shown before the task itself is read. */
  subject?: Subject;
  /** That record's company, where the row holds it too. */
  company?: Readonly<{ id: string; name: string }>;
  /** The head of a pane that opens on a record of its own, and whom it names. */
  record?: Readonly<{
    head: (due: WorkDue | undefined) => ReactNode;
    ids: readonly string[];
  }>;
  /** The line under the task's words, such as a signal from the buyer. */
  meta?: ReactNode;
  /** The host's verbs, after the task's own. */
  beside?: ReactNode;
  /** Lines about those verbs, under the row. */
  under?: ReactNode;
  /** Draws the task's facts among the host's; alone they are the grid. */
  facts?: (own: readonly Fact[]) => ReactNode;
  /** The host's own reasons, first in the fold unless in sight. */
  reasons?: ReactNode;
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

/**
 * Which record heads the pane, the company over it, and the links neither
 * names. Records the reader cannot open are left out, so "more" never promises
 * a chip that would not draw.
 */
function useTaskRecords(task: Activity | undefined, look: TaskHomeLook) {
  const hidden = useHiddenCoreFeatures();
  const links = mostSpecificFirst(task?.links ?? []).filter((link) =>
    recordEnabled(link.entity_type, hidden),
  );
  if (look.record) {
    const { ids } = look.record;
    return { rest: links.filter((link) => !ids.includes(link.entity_id)) };
  }
  const first: Subject | undefined =
    look.subject ??
    (links[0] && { type: links[0].entity_type, id: links[0].entity_id });
  const linked = links.find(
    (link) => link.entity_type === "company" && link.entity_id !== first?.id,
  );
  const company: Readonly<{ id: string; name?: string }> | undefined =
    look.company ?? (linked && { id: linked.entity_id });
  return {
    first,
    company,
    rest: links.filter(
      (link) => link.entity_id !== first?.id && link.entity_id !== company?.id,
    ),
  };
}

/** Whether the pane is headed by a record, so the task's words are its bubble. */
export function useTaskHasRecord(
  task: Activity | undefined,
  look: TaskHomeLook,
): boolean {
  return Boolean(useTaskRecords(task, look).first ?? look.record);
}

/**
 * The record, then why now over the task's words. A task about no record is
 * headed by its own words, and what Margince says of it is the bubble.
 */
export function TaskHomeHead({
  task,
  look,
  titleId,
}: Readonly<{
  task: Activity | undefined;
  look: TaskHomeLook;
  titleId?: string;
}>) {
  const t = useT();
  const { first, company } = useTaskRecords(task, look);
  const due = useTaskHomeDue(task, look.when);
  const words = look.title ?? (task && <TaskSubject task={task} />);
  const headed = first !== undefined || look.record !== undefined;
  const bubble = words && <Voice kind="suggestion">{words}</Voice>;
  const over = company && (
    <EntityRef kind="company" id={company.id} name={company.name} />
  );
  if (look.print)
    return (
      <TaskPrintHead
        look={look}
        due={due}
        titleId={titleId}
        words={words}
        records={
          headed && (
            <>
              {over}
              {first && <RecordName record={first} />}
            </>
          )
        }
      />
    );
  return (
    <>
      <WorkDetailHead
        titleId={titleId}
        above={over}
        title={
          first ? <RecordName record={first} /> : (words ?? t("tasks.detail"))
        }
      />
      <SayWithDue due={due} meta={look.meta}>
        {headed ? bubble : look.story}
      </SayWithDue>
    </>
  );
}

/**
 * The head on Home's paper. The task's words are the title under its records,
 * or the lead sentence under a deal's own head, and the story follows.
 */
function TaskPrintHead({
  look,
  due,
  titleId,
  words,
  records,
}: Readonly<{
  look: TaskHomeLook;
  due: WorkDue | undefined;
  titleId?: string;
  words: ReactNode;
  records: ReactNode;
}>) {
  const t = useT();
  return (
    <>
      {look.record ? (
        <>
          {look.record.head(due)}
          {words && (
            <div className="home-lead-say">
              <Voice kind="suggestion">{words}</Voice>
            </div>
          )}
        </>
      ) : (
        <WorkDetailHead
          said
          titleId={titleId}
          above={records}
          due={due}
          title={words ? <Voice inline>{words}</Voice> : t("tasks.detail")}
        />
      )}
      {look.story && <div className="task-home-story">{look.story}</div>}
      {look.meta && <div className="t-caption">{look.meta}</div>}
      {look.reasons}
    </>
  );
}

// The row's own label costs no read; a link alone is named by the shared one.
function RecordName({ record }: Readonly<{ record: Subject }>) {
  const { type, id, label } = record;
  if (type === "activity") return label;
  if (!label) return <EntityRef kind={type} id={id} />;
  return <AppLink href={subjectHref({ subject: record })}>{label}</AppLink>;
}

function SayWithDue({
  due,
  meta,
  children,
}: Readonly<{ due?: WorkDue; meta?: ReactNode; children: ReactNode }>) {
  if (!due && !meta && !children) return null;
  return (
    <VoiceBlock label={due && <WorkDetailDue due={due} />} meta={meta}>
      {children}
    </VoiceBlock>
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

/** The task's deadline, or Done once it is done. Until the task is read, the queue's words. */
function useTaskHomeDue(
  task: Activity | undefined,
  when: TaskHomeLook["when"],
): WorkDue | undefined {
  const t = useT();
  const own = useTaskDueWords(task ?? {});
  const now = useNow(60_000);
  const { day } = useTaskDueClocks()(task?.due_has_time, task?.due_intent);
  if (task?.is_done) return { text: t("tasks.isDone"), late: false };
  const queued =
    when && (!task || queueWordsHold(when, task.due_at)) ? when : undefined;
  const text = queued?.text ?? own;
  if (!text) return undefined;
  return {
    text,
    late: queued ? queued.urgent : !!task && taskLate(task, day, now),
  };
}

/** What kind of work it is, who holds it when that is not the reader, and what else it is filed on. */
export function TaskHomeFacts({
  task,
  look,
}: Readonly<{ task: Activity; look: TaskHomeLook }>) {
  const t = useT();
  const viewer = useViewerId();
  const { rest } = useTaskRecords(task, look);
  const facts: Fact[] = [
    {
      key: "type",
      term: t("task.type.label"),
      value: t(taskTypeLabel(taskTypeOf(task))),
    },
  ];
  // Who holds it stays in sight, since a colleague's task shows no verbs.
  if (!task.assignee_id || task.assignee_id !== viewer)
    facts.push({
      key: "holder",
      term: t("log.assignee"),
      value: <TaskAssignee id={task.assignee_id} />,
    });
  if (rest.length > 0)
    facts.push({
      key: "links",
      term: t("rel.counterparty"),
      value: <TaskHomeLinks links={rest} />,
      block: true,
    });
  return (
    <WorkDetailFacts>
      {look.facts ? look.facts(facts) : <FactList grid facts={facts} />}
    </WorkDetailFacts>
  );
}

function TaskHomeLinks({
  links,
}: Readonly<{ links: NonNullable<Activity["links"]> }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const [all, setAll] = useState(false);
  const waiting = all ? 0 : Math.max(0, links.length - FIRST_LINKS);
  return (
    <span className="task-home-links">
      <RecordLinkChips links={waiting ? links.slice(0, FIRST_LINKS) : links} />
      {waiting > 0 && (
        <Button variant="link" onClick={() => setAll(true)}>
          {plural("tasks.moreLinks", waiting, {
            count: formatNumber(waiting, locale),
          })}
        </Button>
      )}
    </span>
  );
}

/** The task's verbs and the host's. A colleague's task leaves the host's alone. */
export function TaskHomeActions({
  look,
  elsewhere,
  ...verbs
}: Omit<ComponentProps<typeof TaskHomeVerbs>, "beside"> &
  Readonly<{ look: TaskHomeLook; elsewhere: boolean }>) {
  return (
    <>
      {elsewhere ? (
        look.beside && <WorkDetailVerbs>{look.beside}</WorkDetailVerbs>
      ) : (
        <TaskHomeVerbs {...verbs} beside={look.beside} />
      )}
      {look.under}
    </>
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
  beside,
}: Readonly<{
  contactMode?: TaskContactMode;
  task: Activity;
  canAct: boolean;
  update: ReturnType<typeof useTaskUpdate>;
  own: RefObject<HTMLSpanElement | null>;
  onLog: () => void;
  /** The host's verbs, at the end of the row. */
  beside?: ReactNode;
}>) {
  const t = useT();
  const next = useTaskDetailSteps(task, contactMode);
  const reminds = useRemindsReader(task.assignee_id);
  const [moving, setMoving] = useState(false);
  if (!canAct && next.steps === null && !next.others)
    return beside ? <WorkDetailVerbs>{beside}</WorkDetailVerbs> : null;
  return (
    <>
      <WorkDetailVerbs>
        {canAct && next.pending && <TaskNextStepsPending />}
        {next.steps}
        {canAct && (
          <span ref={own} className="task-detail-own">
            <TaskQuickActions
              showComplete={
                !next.pending && task.source_system !== HOLDER_REVIEW
              }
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
        {beside}
      </WorkDetailVerbs>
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
