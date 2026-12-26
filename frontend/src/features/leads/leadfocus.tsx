// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import type { components } from "../../api/schema";
import { useAssignOnPage } from "../../components/assigncolleague";
import { ClaimRefused, claimStep } from "../../components/claimstep";
import { EntityRef } from "../../components/entityref";
import { useJustInStep, useLastExchange } from "../../components/latestinbound";
import { LogActivityAction } from "../../components/logactivity.action";
import { Button } from "../../design-system/atoms";
import {
  FocusCard,
  type FocusMore,
  type FocusStep,
} from "../../design-system/focuscard";
import { Plus } from "../../design-system/icons";
import type { RecordTimeline } from "../../design-system/recordtimeline";
import { StandingDims } from "../../design-system/standingdims";
import { taskDueOnDay } from "../../format/calendarday";
import { useLocale, usePlural, useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { useCompanyZone } from "../../lib/companyzone";
import { unconfirmedReplyScore } from "../../lib/leadassessment";
import { useLeadDisqualifyReasons } from "../../lib/leaddisqualifyreasons";
import { useMemberName } from "../../lib/membernames";
import { navigate } from "../../lib/router";
import { latestEvidence, latestWord } from "../../lib/standinglatest";
import { type PeekTask, tasksPeek } from "../../lib/standingpeeks";
import { useViewerZone } from "../../lib/viewerzone";
import {
  LEAD_MOVE_SAYS,
  type LeadFocusMove,
  leadFocusMove,
  leadFocusSignals,
  leadFocusStatus,
} from "./leadfocusmap";
import { useMayClaimLead } from "./leadheader";
import type { Lead, LeadWriter } from "./leads";
import { useLeadScore } from "./leadscore.queries";
import { standingReasons } from "./leadstanding";
import { leadDims, leadNext, type ReadingContext } from "./leadstandingparts";
import { LeadHistoryTimeline } from "./leadtimeline";

type Activity = components["schemas"]["Activity"];

/**
 * The lead's Focus card on its Overview. The status says how long the lead
 * has waited or what engaged it. The step is the move, with Log call for the
 * touch. The signals are speed to the first touch, fit, source and an
 * unlinked company. The score's rows open from the status line, and the
 * lead's time runs across the card's foot.
 */
export function LeadFocusCard({
  lead,
  writer,
  thread,
  asOf,
  onLogged,
  onOpenEmail,
}: Readonly<{
  lead: Lead;
  writer: LeadWriter;
  // The lead's unfiltered activity page.
  thread: RecordTimeline;
  asOf: string;
  onLogged?: () => void;
  onOpenEmail?: (activityId: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const companyZone = useCompanyZone();
  const markedBy = useMemberName(lead.first_response_marked_by).data;
  const ctx: ReadingContext = { t, locale, zone, record: zone, asOf, markedBy };
  const reasons = standingReasons(useLeadDisqualifyReasons());
  const explain = useLeadScore(lead);
  const factors = explain.data?.explained
    ? (explain.data.current?.factors ?? [])
    : undefined;
  const [logging, setLogging] = useState(false);
  const focus = leadFocusStatus(lead, ctx, reasons);
  const move = leadFocusMove(lead, ctx);
  const inbound = useJustInStep();
  const exchange = useLastExchange("lead", lead.id, onOpenEmail);
  const canAddTask = useCanWrite("activity", "create") && !writer.readOnly;
  const more = useLeadMore(lead, thread.activities, ctx, companyZone);
  // Qualify and Email are the head's, beside this card, so the step offers
  // only the call that makes the touch.
  const step = moveStep(
    move,
    move.kind === "qualify" ? undefined : (
      <Button onClick={() => setLogging(true)}>
        {t("lead.focus.logCall")}
      </Button>
    ),
  );
  const assign = useAssignOnPage("lead", lead);
  const { steps, statement } = useLeadSteps(lead, writer, assign.ask, [
    step,
    inbound,
  ]);
  const openHistory = () =>
    navigate({ screen: "leads", id: lead.id, id2: "history" });
  return (
    <>
      <ClaimRefused kind="lead" ownerId={lead.owner_id} claim={writer.claim} />
      {assign.list}
      <FocusCard
        status={{
          ...focus.status,
          // A merged-away lead's reader wants the lead it became.
          driver: lead.merged_into_id ? (
            <>
              {focus.status.driver}{" "}
              <EntityRef kind="lead" id={lead.merged_into_id} />
            </>
          ) : (
            focus.status.driver
          ),
        }}
        steps={steps}
        statement={statement}
        empty={lead.archived_at ? null : undefined}
        add={
          canAddTask && !lead.archived_at ? (
            <AddTask lead={lead} onLogged={onLogged} />
          ) : undefined
        }
        more={more}
        evidence={
          (focus.note
            ? { head: t("lead.focus.closeNote"), quote: focus.note }
            : undefined) ??
          exchange ??
          latestEvidence(
            latestWord(thread.activities, { ...ctx, onOpen: openHistory }),
          )
        }
        signals={leadFocusSignals(lead, factors, ctx)}
        driving={focus.driving}
        measures={
          lead.archived_at ||
          unconfirmedReplyScore(lead, factors) ? undefined : (
            <StandingDims
              label={t("lead.score")}
              dims={leadDims(factors, ctx)}
            />
          )
        }
        timeline={
          <LeadHistoryTimeline
            lead={lead}
            thread={thread}
            asOf={asOf}
            gapTone={focus.driving === "speed" ? focus.status.tone : undefined}
            bare
          />
        }
      />
      {logging && (
        <LogActivityAction
          entityType="lead"
          entityId={lead.id}
          askedKind="call"
          openOnMount
          onLogged={onLogged}
          onClose={() => setLogging(false)}
        />
      )}
    </>
  );
}

// A lead nobody owns asks its reader to keep it or hand it on first. Nobody else
// may change such a lead, so for them that step stands alone, where the refusal
// would.
function useLeadSteps(
  lead: Lead,
  writer: LeadWriter,
  onAssign: () => void,
  own: readonly (FocusStep | undefined)[],
): Readonly<{ steps: FocusStep[]; statement?: string }> {
  const t = useT();
  const claimable = useMayClaimLead(lead);
  const others = own.filter((each): each is FocusStep => each !== undefined);
  if (claimable) {
    const claim = claimStep("lead", lead.version, writer.claim, onAssign, t);
    return { steps: writer.readOnly ? [claim] : [claim, ...others] };
  }
  return {
    steps: others,
    statement: writer.readOnly ? writer.readOnlyReason : undefined,
  };
}

function moveStep(
  move: LeadFocusMove,
  verbs: FocusStep["action"],
): FocusStep | undefined {
  if (move.kind === "none") {
    return undefined;
  }
  return {
    key: `lead-${move.kind}`,
    kind: move.urgent ? "urgent" : "task",
    title: move.title,
    says: LEAD_MOVE_SAYS[move.kind],
    late: move.late,
    sub: move.sub,
    why: move.why,
    action: verbs,
  };
}

// The step a reader adds when none is set: a task on the lead.
function AddTask({
  lead,
  onLogged,
}: Readonly<{ lead: Lead; onLogged?: () => void }>) {
  return (
    <LogActivityAction
      entityType="lead"
      entityId={lead.id}
      askedKind="task"
      triggerIcon={<Plus aria-hidden />}
      onLogged={onLogged}
    />
  );
}

// The open tasks behind the one the step names. A lead has no task list of
// its own, so they open the work queue.
function useLeadMore(
  lead: Lead,
  activities: readonly Activity[],
  ctx: ReadingContext,
  companyZone: string,
): FocusMore {
  const plural = usePlural();
  const more = leadNext(lead, { ...ctx, record: companyZone }).more;
  const openQueue = () => navigate({ screen: "worklist" });
  return {
    count: more,
    onOpen: openQueue,
    peek: tasksPeek(
      otherTasks(lead, activities, companyZone).slice(0, more),
      { ...ctx, plural, companyZone },
      more,
      openQueue,
    ),
  };
}

// The open tasks on the page behind the one the step draws, nearest date
// first, undated last. The lead keeps only that one task's subject, so the
// first task that matches it and its date is the one the step draws.
function otherTasks(
  lead: Lead,
  activities: readonly Activity[],
  zone: string,
): PeekTask[] {
  const dueOn = (row: Activity) =>
    Date.parse(
      row.due_at
        ? taskDueOnDay(row.due_at, row.due_has_time, row.due_intent, zone)
        : "9999-12-31",
    );
  const open = activities
    .filter((row) => row.kind === "task" && !row.is_done && !row.archived_at)
    .sort((a, b) => dueOn(a) - dueOn(b));
  const named = open.findIndex(
    (row) =>
      row.subject === lead.next_task_subject &&
      (row.due_at ?? null) === (lead.next_task_due_at ?? null),
  );
  return open
    .filter((_, index) => index !== named)
    .map((row) => ({
      id: row.id,
      subject: row.subject ?? "",
      dueAt: row.due_at,
      dueHasTime: row.due_has_time,
      dueIntent: row.due_intent,
    }));
}
