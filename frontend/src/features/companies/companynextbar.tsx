import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { colleagueWorkStep } from "../../components/latestinbound";
import { taskLine, useTaskHolder } from "../../components/taskassignee";
import type { FocusMore, FocusStep } from "../../design-system/focuscard";
import { taskDueOnDay, taskDueZone } from "../../format/calendarday";
import { formatDueCompact } from "../../format/format.dates";
import { useLocale, usePlural, useT, type Words } from "../../i18n";
import { colleagueWork } from "../../lib/colleaguework";
import { taskDueClocks, useCompanyZone } from "../../lib/companyzone";
import { type LatePromise, latePromise } from "../../lib/latepromise";
import { momentReason, momentSays } from "../../lib/momentsays";
import {
  setAsideSnooze,
  useReadsOnly,
  useSetAsideWords,
} from "../../lib/setasidewords";
import { tasksPeek } from "../../lib/standingpeeks";
import { taskDetail } from "../../lib/taskdetail";
import { useViewerZone } from "../../lib/viewerzone";
import { useCompanySetAside } from "./companysetaside";
import {
  briefVerb,
  MayBeDoneVerb,
  type MomentVerbs,
  momentBasis,
  momentDefer,
  momentFallbackVerb,
  momentVerb,
} from "./companytodayverbs";

type Company360 = components["schemas"]["Company360"];
type NextStep = NonNullable<Company360["next_steps"]>["data"][number];

/**
 * The open task a moment's promise rests on, when the server named one. Only
 * that task dates the lateness: an overdue row the moment does not cite is a
 * different promise.
 */
export function promisedTask(view: Company360): NextStep | undefined {
  const moment = view.moment;
  if (!moment || moment.rule === "nothing_needed") {
    return undefined;
  }
  const cited = new Set(
    moment.evidence
      .filter((item) => item.type === "task" && item.id)
      .map((item) => item.id),
  );
  return view.next_steps?.data.find((step) => cited.has(step.activity_id));
}

/** The task the step names: the moment's own when it names something owed,
 *  else the first open one. When the open work is all colleagues', the step
 *  names none of it as the reader's. */
export function nextBarTask(view: Company360): NextStep | undefined {
  if (colleagueWork(view.moment)) {
    return undefined;
  }
  return view.moment && view.moment.rule !== "nothing_needed"
    ? promisedTask(view)
    : view.next_steps?.data[0];
}

/**
 * How late the step's task is, or nothing when it is on time. The badge and
 * the sentence under it give one count.
 */
export function nextBarLateness(
  view: Company360,
  zone: string,
  words: Words,
  companyZone: string = zone,
): LatePromise | undefined {
  const task = nextBarTask(view);
  if (!task?.due_at) return undefined;
  const dayZone = taskDueZone(task.due_has_time, zone, companyZone);
  return latePromise(
    taskDueOnDay(task.due_at, task.due_has_time, task.due_intent, dayZone),
    view.as_of,
    dayZone,
    "task",
    words,
  );
}

/**
 * How many other open tasks stand behind the step. Only a whole page can be
 * counted; a cut one would understate the list.
 */
export function otherTasks(
  view: Company360,
  shown: NextStep | undefined,
): number | undefined {
  const steps = view.next_steps;
  if (!steps || steps.page.has_more) {
    return undefined;
  }
  return steps.data.length - (shown ? 1 : 0);
}

/**
 * Where the colleague line leads. Commitments alone are not on the Tasks tab,
 * so the server names the contact they came from instead.
 */
function colleagueTarget(
  moment: NonNullable<Company360["moment"]>,
  opens: Readonly<{ tasks: () => void; meetings: () => void }>,
  onOpenRecord?: (entityType: string, entityId: string) => void,
): (() => void) | undefined {
  const to = moment.recommended_action.destination;
  if (to?.surface === "meeting_list") {
    return opens.meetings;
  }
  if (to?.surface !== "record") {
    return opens.tasks;
  }
  const { entity_type: type, entity_id: id } = to;
  return type && id && onOpenRecord ? () => onOpenRecord(type, id) : undefined;
}

/** The account's candidate for the Focus card's step slot, and the tasks
 *  behind it. `about` is what the moment cites. */
export type CompanyNext = Readonly<{
  steps: FocusStep[];
  about: readonly string[];
  more?: FocusMore;
  // A set-aside the server refused.
  failure?: Error | null;
}>;

/**
 * The one thing to do next on the account: the server's moment when it names
 * something owed, else the first open task. The verbs are the ones the moment
 * card always had. The step opens what the server named or, failing that, a
 * surface the page owns.
 */
export function useCompanyNext({
  view,
  onOpenRecord,
  onOpenTask,
  onOpenTasks,
  onOpenMeetings,
  onPrepareMeeting,
  onDraftTo,
  onLogActivity,
}: Readonly<{
  view: Company360;
  onOpenRecord?: (entityType: string, entityId: string) => void;
  onOpenTask?: (activityId: string) => void;
  onOpenTasks: () => void;
  onOpenMeetings: () => void;
  onPrepareMeeting?: (activityId: string) => void;
  onDraftTo?: (contactId: string) => void;
  onLogActivity?: () => void;
}>): CompanyNext {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const companyZone = useCompanyZone();
  const { deferOf, failure } = useCompanySetAside(view.company.id);
  const words = useSetAsideWords(useReadsOnly("company", view.company));
  const fallback = momentFallbackVerb({
    view,
    t,
    onOpenTask,
    onDraftTo,
    onLogActivity,
  });
  const moment =
    view.moment && view.moment.rule !== "nothing_needed"
      ? view.moment
      : undefined;
  const task = nextBarTask(view);
  const said = nextBarLateness(view, zone, { t, plural, locale }, companyZone);
  // The step's task is the account's, not the reader's: its line names who holds it.
  const holder = useTaskHolder(task?.assignee_id, task?.assignee_name);
  const parts: StepParts = {
    late: said && { label: said.badge, tone: "danger" },
    heldBy: (rest) => (task ? taskLine([holder, rest]) : rest),
  };
  const more = moreTasks(
    view,
    task,
    { t, plural, locale, zone, companyZone },
    { onOpenTasks, onOpenTask },
  );
  if (moment) {
    const defer = momentDefer(moment, deferOf);
    const step = momentStep(moment, task, parts, {
      sentence: said?.sentence,
      verbs: moment.may_be_done
        ? {
            action: (
              <MayBeDoneVerb moment={moment} companyId={view.company.id} />
            ),
          }
        : (briefVerb(moment, onPrepareMeeting) ??
          momentVerb({ moment, onOpenRecord, fallback })),
    });
    return {
      steps: [
        {
          ...step,
          snooze: setAsideSnooze(defer, words),
        },
      ],
      about: moment.evidence.flatMap((item) => (item.id ? [item.id] : [])),
      more,
      failure,
    };
  }
  const colleagues = colleagueWork(view.moment);
  if (colleagues) {
    return {
      steps: [
        colleagueWorkStep(
          colleagues,
          colleagueTarget(
            colleagues,
            { tasks: onOpenTasks, meetings: onOpenMeetings },
            onOpenRecord,
          ),
        ),
      ],
      about: [],
      more,
      failure,
    };
  }
  if (!task) {
    return { steps: [], about: [], more, failure };
  }
  const due =
    task.due_at &&
    t("co.next.due", {
      when: formatDueCompact(
        task.due_at,
        task.due_has_time,
        locale,
        taskDueClocks(task.due_has_time, task.due_intent, zone, companyZone)
          .print,
        task.due_intent,
      ),
    });
  return {
    steps: [
      {
        key: `task-${task.activity_id}`,
        kind: parts.late ? "urgent" : "task",
        title: task.subject,
        writtenBy: "typed",
        late: parts.late,
        detail: taskDetail(task),
        sub: parts.heldBy(due || undefined),
        ...fallback,
      },
    ],
    about: [],
    more,
    failure,
  };
}

// What every candidate the account's step draws shares: how late its task is,
// and the line naming who holds it.
type StepParts = Readonly<{
  late?: FocusStep["late"];
  heldBy: (rest: ReactNode) => ReactNode;
}>;

// The moment as a step. The task it cites is the thing to do; the headline is
// the server's sentence about it, kept for a moment that cites none.
function momentStep(
  moment: NonNullable<Company360["moment"]>,
  task: NextStep | undefined,
  { late, heldBy }: StepParts,
  { sentence, verbs }: Readonly<{ sentence?: string; verbs: MomentVerbs }>,
): FocusStep {
  return {
    key: `moment-${moment.rule}`,
    // A company moment is an owed promise or a meeting today. Both outrank a new mail.
    kind: "urgent",
    title: task?.subject ?? moment.headline,
    // The account's task row does not say when a template or a model worded it.
    writtenBy: task ? "typed" : "deterministic",
    says: task ? undefined : momentSays(moment),
    late,
    detail: task && taskDetail(task),
    // A task's line names who holds it, so it stays with the task.
    ...(task
      ? { sub: heldBy(sentence ?? moment.why_now) }
      : momentReason(moment, moment.why_now)),
    insight: momentBasis(moment),
    insightIds: moment.evidence.map((item) => item.id ?? item.label),
    ...verbs,
  };
}

// The open tasks behind the step: how many, and which, naming each on hover.
// Only a whole page can be counted, so a cut one draws no count.
function moreTasks(
  view: Company360,
  shown: NextStep | undefined,
  words: Parameters<typeof tasksPeek>[1],
  {
    onOpenTasks,
    onOpenTask,
  }: Readonly<{
    onOpenTasks: () => void;
    onOpenTask?: (activityId: string) => void;
  }>,
): FocusMore | undefined {
  const count = otherTasks(view, shown);
  if (count === undefined) {
    return undefined;
  }
  const others = (view.next_steps?.data ?? []).filter(
    (step) => step.activity_id !== shown?.activity_id,
  );
  return {
    count,
    onOpen: onOpenTasks,
    peek: tasksPeek(
      others.map((step) => ({
        id: step.activity_id,
        subject: step.subject,
        dueAt: step.due_at,
        dueHasTime: step.due_has_time,
        dueIntent: step.due_intent,
        overdue: step.overdue,
      })),
      words,
      count,
      onOpenTask,
    ),
  };
}
