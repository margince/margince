import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { interactionIcon } from "../../components/interactionchrome";
import { colleagueWorkStep } from "../../components/latestinbound";
import { TaskTerms } from "../../components/taskassignee";
import { TaskCallAction } from "../../components/tasknextsteps";
import { Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import type { FocusMore, FocusStep } from "../../design-system/focuscard";
import { SourceLink } from "../../design-system/sourcelink";
import { taskDueOnDay, taskDueZone } from "../../format/calendarday";
import { daysPast } from "../../format/lateness";
import {
  type Locale,
  type PluralTranslator,
  type Translator,
  useLocale,
  usePlural,
  useT,
} from "../../i18n";
import { colleagueWork } from "../../lib/colleaguework";
import { latePromise } from "../../lib/latepromise";
import { momentReason, momentSays } from "../../lib/momentsays";
import { useSourceOpener } from "../../lib/opensource";
import { oneSentence } from "../../lib/sentences";
import { tasksPeek } from "../../lib/standingpeeks";
import { displayedSubject, subjectByModel } from "../../lib/systemdisplay";
import { taskDetail } from "../../lib/taskdetail";
import { momentVerbWrites } from "../../lib/writeverbs";
import { MoveButton } from "../records/movebutton";
import { basisAddsARecord } from "../records/record360";
import {
  MayBeDoneVerbs,
  MomentDoneVerb,
  useMomentSetAside,
} from "./contactmaybedone";
import { ActionVerb } from "./contactmomentverb";
import { owedLateness, recordsTheMoveNames } from "./contactowed";
import { showOpenWork } from "./contactpromises";
import "../records/record360/record360.css";
import { useCompanyZone } from "../../lib/companyzone";
import {
  setAsideSnooze,
  useReadsOnly,
  useSetAsideWords,
} from "../../lib/setasidewords";
import { useViewerZone } from "../../lib/viewerzone";
import { openContactTab } from "../worklist/worklist.return";

// The next step on a contact, for the Focus card at the top of its Overview. It
// is the move the server's ladder picked, else the record's most urgent open
// task. The rest of the open tasks sit behind "+N tasks", which opens the queue.

type Contact360 = components["schemas"]["Contact360"];
type ContactMoment = components["schemas"]["ContactMoment"];
type ContactMomentAction = components["schemas"]["ContactMomentAction"];
type Activity = components["schemas"]["Activity"];

function actionableMoment(moment: ContactMoment | undefined): boolean {
  return Boolean(
    moment &&
      moment.rule !== "thin_relationship" &&
      moment.rule !== "nothing_needed",
  );
}

/**
 * What takes the step slot: the server's move, else the most urgent open task.
 * `rest` is every other open task, the ones behind "+N tasks" and on the Open
 * tasks card, so no task is listed twice.
 */
export function nextBarChoice(
  moment: ContactMoment | undefined,
  view: Contact360,
): Readonly<{
  move?: ContactMoment;
  task?: Activity;
  colleagues?: ContactMoment;
  rest: Activity[];
}> {
  const move = moment && actionableMoment(moment) ? moment : undefined;
  const named = recordsTheMoveNames(move);
  const open = (view.next_steps?.data ?? []).filter(
    (task) => !task.is_done && !named.has(task.id),
  );
  if (move) {
    return { move, rest: open };
  }
  // The open work is all colleagues': no task of theirs is the reader's next step.
  const colleagues = colleagueWork(moment);
  if (colleagues) {
    return { colleagues, rest: open };
  }
  const [task, ...rest] = open;
  return { task, rest };
}

/** The contact's candidates for the Focus card's step slot, and what the slot
 *  says with none. `about` is what the move cites, so the unanswered item it
 *  already names does not stand beside it. */
export type ContactNext = Readonly<{
  steps: FocusStep[];
  about: readonly (string | undefined)[];
  more?: FocusMore;
  empty?: string;
  add?: ReactNode;
}>;

export function useContactNext({
  view,
  onAction,
  onOpenTasks,
  onOpenEmail,
  onAddTask,
}: Readonly<{
  view: Contact360;
  onAction: (action: ContactMomentAction) => void;
  onOpenTasks?: () => void;
  onOpenEmail?: (activityId: string) => void;
  // Opens the task form on this contact; absent where the reader may not log.
  onAddTask?: () => void;
}>): ContactNext {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const companyZone = useCompanyZone();
  const notNow = useMomentSetAside(view.contact.id);
  const setAside = useSetAsideWords(useReadsOnly("contact", view.contact));
  const words: Words = { t, plural, locale, zone, companyZone };
  const { move, task, colleagues, rest } = nextBarChoice(view.moment, view);
  const more =
    onOpenTasks && (move || task || colleagues)
      ? moreTasks(rest, view, words, onOpenTasks)
      : undefined;
  if (move) {
    return {
      steps: [
        momentStep(move, view, words, {
          onAction,
          onOpenEmail,
          notNow,
          setAside,
        }),
      ],
      about: move.evidence.map((item) => item.id),
      more,
    };
  }
  if (colleagues) {
    return {
      // The Commitments card below lists the work and who holds each row.
      steps: [colleagueWorkStep(colleagues, () => showOpenWork(view))],
      about: [],
      more,
    };
  }
  if (task) {
    return { steps: [taskStep(task, view, words)], about: [], more };
  }
  return answer(view, words, onAction, onAddTask);
}

type Words = Readonly<{
  t: Translator;
  plural: PluralTranslator;
  locale: Locale;
  zone: string;
  companyZone: string;
}>;

// The tasks behind "+N tasks": a row leads to the queue, which holds them all.
function moreTasks(
  rows: readonly Activity[],
  view: Contact360,
  words: Words,
  onOpen: () => void,
): FocusMore {
  const { zone, companyZone } = words;
  return {
    count: rows.length,
    onOpen,
    peek: tasksPeek(
      rows.map((row) => ({
        id: row.id,
        subject: row.subject ?? words.t("task.untitled"),
        dueAt: row.due_at,
        dueHasTime: row.due_has_time,
        dueIntent: row.due_intent,
        overdue: row.due_at
          ? daysPast(
              Date.parse(
                taskDueOnDay(
                  row.due_at,
                  row.due_has_time,
                  row.due_intent,
                  taskDueZone(row.due_has_time, zone, companyZone),
                ),
              ),
              Date.parse(view.as_of),
            ).late
          : false,
      })),
      words,
      rows.length,
      onOpen,
    ),
  };
}

// A meeting about to happen, or a promise past its date, outranks what just
// came in; any other move gives way to it.
const URGENT_RULES: ReadonlySet<ContactMoment["rule"]> = new Set([
  "privacy_notice_due",
  "meeting_prep",
  "overdue_promise",
]);

// Rungs whose headline says the rule's name in other words.
const NAMES_ITS_RULE: ReadonlySet<ContactMoment["rule"]> = new Set([
  "awaiting_reply",
  "missing_next_step",
]);

// The status line names the moment's rule, so a headline that only repeats
// that name gives way to the reason under it.
function momentWords(
  moment: ContactMoment,
  reason: string,
  t: Words["t"],
): Readonly<{ said: string; rest?: string }> {
  if (NAMES_ITS_RULE.has(moment.rule)) {
    return oneSentence(reason, "first");
  }
  return moment.headline === t(`contact.moment.rule.${moment.rule}`)
    ? { said: reason }
    : { said: moment.headline, rest: reason };
}

// The server's `why_now` is the only reason: one moment gives one reason, and
// the facts in it are the part a rep judges.
function momentStep(
  moment: ContactMoment,
  view: Contact360,
  words: Words,
  {
    onAction,
    onOpenEmail,
    notNow,
    setAside,
  }: Readonly<{
    onAction: (action: ContactMomentAction) => void;
    onOpenEmail?: (activityId: string) => void;
    notNow: ReturnType<typeof useMomentSetAside>;
    setAside: ReturnType<typeof useSetAsideWords>;
  }>,
): FocusStep {
  const late = owedLateness(moment, view, words.zone, words);
  const defer = notNow.deferOf(moment);
  // A late promise's sentence counts the same calendar days as its badge;
  // the server's counts elapsed days.
  const reason =
    moment.rule === "overdue_promise" && late ? late.sentence : moment.why_now;
  const { said, rest } = momentWords(moment, reason, words.t);
  return {
    key: `moment-${moment.rule}`,
    kind: URGENT_RULES.has(moment.rule) || late ? "urgent" : "task",
    title: said,
    writtenBy: "deterministic",
    says: momentSays(moment),
    late: late ? { label: late.badge, tone: "danger" } : undefined,
    ...momentReason(moment, rest),
    insight: momentSource(moment) && (
      <MomentSource moment={moment} view={view} onOpenEmail={onOpenEmail} />
    ),
    insightIds: moment.evidence
      .filter((item) => item.type === "activity")
      .slice(0, 1)
      .map((item) => item.id ?? item.label),
    ...momentVerbs(moment, view, onAction, notNow.failure),
    // The may-be-done verbs carry their own "Not yet", which is this same
    // dismissal, so a snooze beside them would offer one act twice.
    snooze:
      moment.may_be_done || moment.rule === "privacy_notice_due"
        ? undefined
        : setAsideSnooze(defer, setAside),
  };
}

// The verbs split as the Focus card takes them: one that writes nothing (a
// call, an open) stays for a reader who may change nothing.
function momentVerbs(
  moment: ContactMoment,
  view: Contact360,
  onAction: (action: ContactMomentAction) => void,
  failure: ReturnType<typeof useMomentSetAside>["failure"],
): Pick<FocusStep, "open" | "action"> {
  // A card asking whether the promise is done leads with Done, and carries the
  // call as a second action.
  if (moment.may_be_done) {
    const calls = moment.secondary_actions?.filter(
      (action) => action.kind === "call",
    );
    return {
      open: calls?.map((action) => (
        <ActionVerb
          key={action.kind}
          action={action}
          contact={view.contact}
          onAction={onAction}
        />
      )),
      action: (
        <MayBeDoneVerbs
          moment={moment}
          question={moment.may_be_done}
          view={view}
        />
      ),
    };
  }
  const lead = (
    <ActionVerb
      action={moment.recommended_action}
      contact={view.contact}
      primary
      onAction={onAction}
    />
  );
  const leadWrites = momentVerbWrites(moment.recommended_action.kind);
  // Writing stays one press away when the server leads with the call.
  const writing =
    moment.recommended_action.kind === "call"
      ? moment.secondary_actions?.filter(
          (action) => action.kind === "draft_reply",
        )
      : undefined;
  return {
    open: leadWrites ? undefined : lead,
    action: (
      <>
        {leadWrites && lead}
        {writing?.map((action) => (
          <ActionVerb
            key={action.kind}
            action={action}
            contact={view.contact}
            onAction={onAction}
          />
        ))}
        {moment.done && (
          <MomentDoneVerb done={moment.done} contactId={view.contact.id} />
        )}
        {failure && <ErrorLine error={failure} inline />}
      </>
    ),
  };
}

// The first record the move rests on that its headline does not name.
function momentSource(moment: ContactMoment) {
  return basisAddsARecord(moment)
    ? moment.evidence.find((entry) => entry.type === "activity")
    : undefined;
}

// That record as a link to it.
function MomentSource({
  moment,
  view,
  onOpenEmail,
}: Readonly<{
  moment: ContactMoment;
  view: Contact360;
  onOpenEmail?: (activityId: string) => void;
}>) {
  const t = useT();
  const openerFor = useSourceOpener(onOpenEmail);
  const item = momentSource(moment);
  if (!item) {
    return null;
  }
  // A source the page has read opens in its reader. Any other source, or one
  // no reader may open, leads to the History tab.
  const activity = view.activities?.data.find((row) => row.id === item.id);
  const inPlace =
    activity &&
    openerFor({
      id: activity.id,
      kind: activity.kind,
      contentState: activity.content_state,
    });
  const open = inPlace ?? (() => openContactTab(view.contact.id, "timeline"));
  return (
    <>
      <span>{t("co.suggest.basedOn")}</span>{" "}
      <SourceLink icon={interactionIcon(activity?.kind)} onOpen={open}>
        {item.label}
      </SourceLink>
    </>
  );
}

function taskStep(task: Activity, view: Contact360, words: Words): FocusStep {
  const { t } = words;
  const dayZone = taskDueZone(task.due_has_time, words.zone, words.companyZone);
  const late =
    task.due_at &&
    latePromise(
      taskDueOnDay(task.due_at, task.due_has_time, task.due_intent, dayZone),
      view.as_of,
      dayZone,
      "task",
      words,
    );
  return {
    key: `task-${task.id}`,
    kind: late ? "urgent" : "task",
    title: displayedSubject(task) ?? t("task.untitled"),
    writtenBy: subjectByModel(task) ? "model" : "typed",
    says: subjectByModel(task) ? "suggestion" : undefined,
    late: late ? { label: late.badge, tone: "danger" } : undefined,
    detail: taskDetail(task),
    sub: <TaskTerms task={task} />,
    // A call and opening the task write nothing, so every reader keeps them.
    open: (
      <>
        <TaskCallAction task={task} pageContact={view.contact} />
        <MoveButton
          contactId={view.contact.id}
          move={{ action: "open_task", arguments: { activity_id: task.id } }}
        />
      </>
    ),
  };
}

// No move and no task. A quiet rung on a record whose tasks the reader saw in
// full says no follow-up task is recorded, and no more: it does not claim that
// nothing is left to do. An unread reading, a withheld source and a
// relationship with nothing recorded say what they do know instead.
function answer(
  view: Contact360,
  { t }: Words,
  onAction: (action: ContactMomentAction) => void,
  onAddTask?: () => void,
): ContactNext {
  const moment = view.moment;
  const omitted = new Set(view.sections_omitted);
  const withheld = [
    ...(omitted.has("moments") ? [t("today.source.moments")] : []),
    ...(omitted.has("next_steps") ? [t("today.source.nextSteps")] : []),
  ];
  if (withheld.length > 0) {
    return {
      steps: [],
      about: [],
      empty: t("today.withheld", { sections: withheld.join(", ") }),
    };
  }
  if (!moment) {
    return { steps: [], about: [], empty: t("record.notShown") };
  }
  if (moment.rule === "thin_relationship") {
    const verb = (
      <ActionVerb
        action={moment.recommended_action}
        contact={view.contact}
        onAction={onAction}
      />
    );
    const writes = momentVerbWrites(moment.recommended_action.kind);
    return {
      steps: [
        {
          key: "moment-thin_relationship",
          kind: "task",
          title: momentWords(moment, moment.why_now, t).said,
          writtenBy: "deterministic",
          why: t("contact.overview.coverage"),
          says: momentSays(moment),
          open: writes ? undefined : verb,
          action: writes ? verb : undefined,
        },
      ],
      about: [],
    };
  }
  return {
    steps: [],
    about: [],
    empty: t("standing.next.noTask"),
    add: onAddTask && (
      <Button variant="ghost" onClick={onAddTask}>
        {t("standing.next.addTask")}
      </Button>
    ),
  };
}
