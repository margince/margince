// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Plus } from "lucide-react";
import type { ReactNode } from "react";
import {
  useJustInStep,
  useLastExchange,
  useLatestInboundRead,
} from "../../components/latestinbound";
import {
  snoozedDueAt,
  TaskQuickActions,
  type useTaskUpdate,
} from "../../components/taskactions";
import {
  currentDueFields,
  useMoveTask,
} from "../../components/taskduedatepick";
import { TaskWriteFailure } from "../../components/taskwritefailure";
import { Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import {
  FocusCard,
  type FocusSnooze,
  type FocusStep,
  withDoors,
} from "../../design-system/focuscard";
import { ProvenanceTag } from "../../design-system/provenance";
import { useRecordTimeline } from "../../design-system/recordtimeline";
import { StandingCitations } from "../../design-system/standingcitations";
import { StandingDims } from "../../design-system/standingdims";
import { formatNumber } from "../../format/format";
import { formatDayMonth } from "../../format/format.dates";
import {
  type Locale,
  type PluralTranslator,
  type Translator,
  useLocale,
  usePlural,
  useT,
} from "../../i18n";
import { useCompanyZone } from "../../lib/companyzone";
import { useSourceOpener } from "../../lib/opensource";
import { reveal } from "../../lib/reveal";
import { useMe } from "../../lib/session";
import { latestEvidence, latestWord } from "../../lib/standinglatest";
import { withStandingLine } from "../../lib/standingline";
import { dueOnDay, tasksPeek } from "../../lib/standingpeeks";
import { useViewerZone } from "../../lib/viewerzone";
import { projectFocusSignals, projectFocusStatus } from "./projectfocusmap";
import { useUndoProjectHealth } from "./projecthealth.queries";
import {
  PROJECT_COMMITMENTS_ANCHOR,
  PROJECT_DEALS_ANCHOR,
} from "./projectreadings";
import type { Project360 } from "./projectsections";
import {
  type NextCommitment,
  nextCommitment,
  projectReading,
} from "./projectstanding";
import { commitmentsPeek, dealsPeek, timePeek } from "./projectstanding.peeks";
import { projectDims } from "./projectstanding.words";
import { ProjectHistoryTimeline } from "./projecttimeline";

type TaskUpdate = ReturnType<typeof useTaskUpdate>;

/**
 * The project's Focus card on its Overview. The status is a rating, the
 * schedule, or the phase. The step is the soonest open task, what the customer
 * just sent, or a rating nobody has given yet. The signals are the planned end,
 * overdue tasks, the customer's last word and the value won.
 */
export function ProjectFocusCard({
  view,
  mayChange,
  statement,
  refusedReasonId,
  taskUpdate,
  canUpdateTask,
  onOpenTask,
  onRate,
  add,
  onOpenHistory,
}: Readonly<{
  view: Project360;
  // The reader may change the project, so a rating is theirs to give.
  mayChange: boolean;
  // Why this reader takes no verb here, where the page knows one.
  statement?: string;
  refusedReasonId?: string;
  taskUpdate: TaskUpdate;
  canUpdateTask: boolean;
  onOpenTask: (activityId: string) => void;
  onRate: () => void;
  // The page's own Add task, for a project with no step.
  add?: ReactNode;
  onOpenHistory: () => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const companyZone = useCompanyZone();
  const ctx = { t, plural, locale, zone, companyZone };
  const history = useRecordTimeline("project", view.project.id, {
    firstPage: view.activities,
    enabled: Boolean(view.activities),
  });
  const openSource = useSourceOpener();
  const focus = projectFocusStatus(view, ctx);
  // The health job's own reason keeps its tag, so a model line stands aside.
  const line = withStandingLine(
    { sentence: focus.status.driver },
    focus.byAI ? undefined : view.standing_line,
    { rows: history.activities, t, locale, zone, open: openSource },
  );
  const task = useNextTaskStep(view, taskUpdate, canUpdateTask, onOpenTask);
  const inbound = useJustInStep();
  const exchange = useLastExchange("project", view.project.id);
  const latestRead = useLatestInboundRead("project", view.project.id).data;
  // Their last message is already the evidence line when it is the last
  // exchange, so the signal would only say it twice.
  const lastInbound =
    !focus.note &&
    latestRead?.last_exchange?.activity.id === latestRead?.last_inbound?.id
      ? undefined
      : latestRead?.last_inbound;
  const rate: FocusStep | undefined =
    focus.unrated && mayChange
      ? {
          key: "rate",
          kind: "task",
          title: t("project.focus.rate"),
          writtenBy: "deterministic",
          says: "suggestion",
          why: t("project.standing.unassessed"),
          action: (
            <Button reasonId={refusedReasonId} onClick={onRate}>
              {t("project.focus.rateVerb")}
            </Button>
          ),
        }
      : undefined;
  const steps = [task?.step, inbound, rate].filter(
    (step): step is FocusStep => step !== undefined,
  );
  return (
    <FocusCard
      status={{
        ...focus.status,
        driver: line.verdict.sentence,
        writtenBy: line.sources ? line.writtenBy : focus.status.writtenBy,
      }}
      modelSources={
        line.sources?.by === "model" ? line.sources.count : undefined
      }
      receipts={
        focus.byAI ? (
          // A block of its own, so the tag keeps its own width.
          <p>
            <ProvenanceTag
              provenance={{ kind: "agent", job: "project_health" }}
            />
          </p>
        ) : line.citations ? (
          <StandingCitations citations={line.citations} />
        ) : undefined
      }
      receiptIds={
        focus.byAI ? undefined : line.citations?.map((citation) => citation.id)
      }
      steps={steps}
      statement={statement}
      empty={view.project.phase === "closed" ? null : undefined}
      add={add}
      more={task?.more}
      evidence={
        (focus.note
          ? { head: t("project.focus.ratingNote"), quote: focus.note }
          : undefined) ??
        exchange ??
        latestEvidence(
          latestWord(history.activities, {
            ...ctx,
            record: zone,
            asOf: view.as_of,
            onOpen: onOpenHistory,
          }),
        )
      }
      signals={withDoors(projectFocusSignals(view, lastInbound, ctx), {
        tasks: { onOpen: reveal(PROJECT_COMMITMENTS_ANCHOR) },
        update: { onOpen: onOpenHistory },
        won: { onOpen: reveal(PROJECT_DEALS_ANCHOR) },
      })}
      driving={focus.driving}
      measures={
        <>
          <StandingDims
            label={t("project.standing.dims")}
            dims={projectDims(view, ctx).map((dim) => ({
              ...dim,
              peek: dimPeek(dim.key, view, ctx),
            }))}
          />
          {focus.byAI && (
            <AIReadingUndo
              view={view}
              mayChange={mayChange}
              refusedReasonId={refusedReasonId}
            />
          )}
        </>
      }
      timeline={
        <ProjectHistoryTimeline
          view={view}
          onOpenHistory={onOpenHistory}
          bare
        />
      }
    />
  );
}

function dimPeek(
  key: string,
  view: Project360,
  ctx: Parameters<typeof commitmentsPeek>[1],
) {
  switch (key) {
    case "time":
      return timePeek(view, ctx);
    case "commitments":
      return commitmentsPeek(view, ctx, reveal(PROJECT_COMMITMENTS_ANCHOR));
    case "deals":
      return dealsPeek(view, ctx);
    default:
      return undefined;
  }
}

// The health job's reading can be taken back, which puts back what stood
// before it. It is a write, so it sits with the readings, not in the headline.
function AIReadingUndo({
  view,
  mayChange,
  refusedReasonId,
}: Readonly<{
  view: Project360;
  mayChange: boolean;
  refusedReasonId?: string;
}>) {
  const t = useT();
  const undo = useUndoProjectHealth(view.project.id);
  const reading = projectReading(view);
  if (!mayChange || reading.kind !== "assessed") {
    return null;
  }
  return (
    <p>
      <Button
        variant="link"
        reasonId={refusedReasonId}
        pending={undo.isPending}
        onClick={() => undo.mutate(reading.id)}
      >
        {t("projectHealth.undoAI")}
      </Button>
      <ErrorLine inline error={undo.error} />
    </p>
  );
}

// How late the task is. A bare "Overdue" names the day it fell due, so the
// line under it does not say it again.
function taskLateness(
  next: NonNullable<ReturnType<typeof nextCommitment>>,
  day: string | undefined,
  {
    t,
    plural,
    locale,
  }: Readonly<{ t: Translator; plural: PluralTranslator; locale: Locale }>,
): FocusStep["late"] {
  if (!next.overdue) {
    return undefined;
  }
  if (next.daysLate > 0) {
    const count = formatNumber(next.daysLate, locale);
    return {
      label: plural("project.standing.daysLate", next.daysLate, { count }),
      tone: "danger",
    };
  }
  return { label: t("project.commitments.overdue"), tone: "danger", on: day };
}

/**
 * The soonest open task as the card's step. Its subject opens it, and its
 * verbs are the task's own (Done, Snooze). The tasks behind it wait as "+N".
 * The verbs write the task at the version its row carries.
 */
function useNextTaskStep(
  view: Project360,
  update: TaskUpdate,
  canUpdate: boolean,
  onOpenTask: (activityId: string) => void,
) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const companyZone = useCompanyZone();
  const me = useMe();
  const move = useMoveTask(update);
  const next = nextCommitment(view, { zone, companyZone });
  if (!next) {
    return undefined;
  }
  const mine = next.assigneeId !== null && next.assigneeId === me.data?.user.id;
  const due =
    next.dueAt &&
    dueOnDay(
      { zone, companyZone },
      next.dueAt,
      next.dueHasTime,
      next.dueIntent,
    );
  const day = due ? formatDayMonth(due.at, locale, due.zone) : undefined;
  const late = taskLateness(next, day, { t, plural, locale });
  const sub = [
    !late?.on && day && t("project.standing.nextDue", { date: day }),
    mine
      ? t("project.standing.assignedYou")
      : next.assigneeName &&
        t("project.standing.assignedTo", { name: next.assigneeName }),
  ].filter(Boolean);
  const step: FocusStep = {
    key: `task-${next.activityId}`,
    kind: next.overdue ? "urgent" : "task",
    title: (
      <button
        type="button"
        className="project-rowlink"
        onClick={() => onOpenTask(next.activityId)}
      >
        {next.subject}
      </button>
    ),
    writtenBy: "typed",
    late,
    sub: sub.length > 0 ? sub.join(" · ") : undefined,
    action: canUpdate ? (
      <>
        <TaskQuickActions
          activityId={next.activityId}
          version={next.version}
          dueAt={null}
          update={update}
        />
        <TaskWriteFailure taskId={next.activityId} update={update} />
      </>
    ) : undefined,
    snooze: canUpdate ? taskSnooze(next, update, move, zone) : undefined,
  };
  return {
    step,
    more: {
      count: next.more,
      onOpen: reveal(PROJECT_COMMITMENTS_ANCHOR),
      peek: tasksPeek(
        (view.commitments?.data ?? []).slice(1).map((row) => ({
          id: row.activity_id,
          subject: row.subject,
          dueAt: row.due_at,
          dueHasTime: row.due_has_time,
          dueIntent: row.due_intent,
          overdue: row.overdue,
        })),
        { t, plural, locale, zone, companyZone },
        next.more,
        onOpenTask,
      ),
    },
  };
}

// Later moves the task's due day on; an undated task has no day to move.
function taskSnooze(
  next: NextCommitment,
  update: TaskUpdate,
  move: ReturnType<typeof useMoveTask>,
  zone: string,
): FocusSnooze | undefined {
  if (!next.dueAt) {
    return undefined;
  }
  const dueAt = next.dueAt;
  return {
    onSnooze: () => {
      const nextDue = snoozedDueAt(
        dueAt,
        next.dueHasTime,
        zone,
        new Date(),
        next.dueIntent,
      );
      if (nextDue) {
        void move({
          id: next.activityId,
          version: next.version,
          to: nextDue,
          back: currentDueFields(dueAt, next.dueHasTime, zone, next.dueIntent),
        });
      }
    },
    pending: update.isPending,
  };
}

/** Add task, for a project whose card has no step. */
export function ProjectAddTask({
  onAddTask,
  refusedReasonId,
}: Readonly<{ onAddTask: () => void; refusedReasonId?: string }>) {
  const t = useT();
  return (
    <Button reasonId={refusedReasonId} onClick={onAddTask}>
      <Plus aria-hidden />
      {t("log.addTask")}
    </Button>
  );
}
