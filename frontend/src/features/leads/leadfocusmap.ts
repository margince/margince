// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The lead's Focus card, worked out from the served lead. Each function maps
// served fields to the card's words in one place. So a field the server adds
// for speed-to-lead or intent changes one branch here.

import type { components } from "../../api/schema";
import type {
  FocusSays,
  FocusSignal,
  FocusStatus,
  FocusStep,
} from "../../design-system/focuscard";
import type { ReadingTone } from "../../design-system/readingtone";
import {
  calendarDaysBetween,
  formatDateAbbrev,
  formatDayMonth,
  formatDuration,
  formatNumber,
} from "../../format/format";
import { translatePlural } from "../../i18n";
import {
  allowsReplyClock,
  leadAssessment,
  nonBuyer,
  unconfirmedReplyScore,
} from "../../lib/leadassessment";
import type { LeadDisqualifyReason } from "../../lib/leaddisqualifyreasons";
import { addedViaFor } from "../../lib/leadorigins";
import { scoreFactorLabel } from "./leadpresentation";
import { firstResponseClock, leadStanding } from "./leadstanding";
import { leadNext, type ReadingContext } from "./leadstandingparts";

type Lead = components["schemas"]["Lead"];
type ScoreFactor = components["schemas"]["LeadScoreFactor"];

/** The keys of the lead's signals, which the status line may name. */
export type LeadSignalKey = "speed" | "fit" | "source" | "company";

export type LeadFocusStatus = Readonly<{
  status: FocusStatus;
  driving?: LeadSignalKey;
  // What a rep wrote about closing the lead, drawn as its evidence.
  note?: string;
}>;

const isEnded = (lead: Lead) =>
  Boolean(lead.merged_into_id) ||
  lead.status === "promoted" ||
  lead.status === "disqualified";

/** Whether the status line carries the AI review's reason, so no card under it repeats it. */
export function focusShowsReview(lead: Lead, t: ReadingContext["t"]): boolean {
  return (
    !isEnded(lead) &&
    Boolean(lead.assessment_reason?.trim() && leadAssessment(lead, t))
  );
}

/**
 * The status line of a lead. It never repeats the status the header chip
 * shows, and never states the rule behind a status as if it happened. An open
 * lead with no first touch leads with how long it has waited. An engaged one
 * leads with the reply or meeting that engaged it, or says none is recorded.
 */
export function leadFocusStatus(
  lead: Lead,
  ctx: ReadingContext,
  reasons: readonly LeadDisqualifyReason[] | undefined,
): LeadFocusStatus {
  const { t, locale, zone, record } = ctx;
  if (isEnded(lead)) {
    const ended = leadStanding(lead, t, locale, zone, record, reasons);
    return {
      status: {
        word: ended.word,
        tone: ended.tone,
        driver: ended.sentence,
        writtenBy: "deterministic",
      },
      note: ended.note,
    };
  }
  const assessment = leadAssessment(lead, t);
  if (assessment) {
    // The reason is set from the AI review alone; the words without it are the
    // catalog's.
    const reviewed = focusShowsReview(lead, t);
    const writtenBy = reviewed ? "model" : "deterministic";
    if (
      allowsReplyClock(lead) &&
      !lead.first_response_at &&
      firstResponseClock(lead)
    ) {
      const wait = firstTouchWait(lead, ctx);
      return {
        status: {
          ...assessment,
          driver: reviewed ? assessment.driver : wait.words,
          tone: wait.tone,
          writtenBy,
        },
        driving: "speed",
      };
    }
    return { status: { ...assessment, writtenBy } };
  }
  if (lead.status === "engaged") {
    return engagedStatus(lead, ctx);
  }
  if (!lead.first_response_at) {
    const wait = firstTouchWait(lead, ctx);
    return {
      status: {
        word: t("lead.focus.noTouch"),
        tone: wait.tone,
        driver: wait.words,
        writtenBy: "deterministic",
      },
      driving: "speed",
    };
  }
  return {
    status: {
      word: t("lead.standing.theirMove"),
      tone: "neutral",
      driver: t("lead.standing.answeredOn", {
        at: formatDateAbbrev(lead.first_response_at, locale, zone),
      }),
      writtenBy: "deterministic",
    },
    driving: "speed",
  };
}

// The signal that moved the lead to Engaged, else the plain fact that none is
// on the record. The status alone is not evidence of a reply.
function engagedStatus(lead: Lead, ctx: ReadingContext): LeadFocusStatus {
  const { t, locale, zone, record } = ctx;
  const evidence = lead.qualification_evidence;
  if (!evidence?.occurred_at) {
    return {
      status: {
        word: t("lead.focus.unconfirmed"),
        tone: "neutral",
        driver: t("lead.focus.engagedUnbacked"),
        writtenBy: "deterministic",
      },
    };
  }
  return {
    status: {
      word: t("lead.standing.inMotion"),
      tone: "success",
      driver: leadStanding(lead, t, locale, zone, record, undefined).sentence,
      writtenBy: "deterministic",
    },
  };
}

export type FirstTouchWait = Readonly<{
  // Whole days since the lead reached the team, in the reader's zone.
  days: number;
  words: string;
  tone: ReadingTone;
}>;

/**
 * How long the lead has waited for its first touch. A response target the
 * server runs says when it is or was due; without one the age is the fact.
 */
export function firstTouchWait(
  lead: Lead,
  ctx: ReadingContext,
): FirstTouchWait {
  const { t, locale, zone } = ctx;
  const from = lead.routed_at ?? lead.created_at;
  const days = Math.max(
    0,
    calendarDaysBetween(new Date(from), new Date(ctx.asOf), zone),
  );
  const clock = firstResponseClock(lead);
  if (clock?.state === "breached" || clock?.state === "at_risk") {
    const breached = clock.state === "breached";
    return {
      days,
      words: t(breached ? "lead.sla.overdueSince" : "lead.sla.dueBy", {
        at: formatDayMonth(clock.deadline, locale, zone),
      }),
      tone: breached ? "danger" : "warning",
    };
  }
  return {
    days,
    words:
      days === 0
        ? t("lead.focus.addedToday")
        : translatePlural(locale, "lead.focus.addedDaysAgo", days, {
            count: formatNumber(days, locale),
          }),
    tone: days === 0 ? "neutral" : "warning",
  };
}

/** The four signals: speed to the first touch, fit, where the lead came
 *  from, and the company it named while no company is linked. */
export function leadFocusSignals(
  lead: Lead,
  factors: readonly ScoreFactor[] | undefined,
  ctx: ReadingContext,
): FocusSignal[] {
  const company = lead.company_name?.trim();
  return [
    speedSignal(lead, ctx),
    fitSignal(lead, factors, ctx),
    sourceSignal(lead, factors, ctx),
    ...(!lead.company_id && company
      ? [
          {
            key: "company",
            label: ctx.t("lead.readings.company"),
            value: company,
            detail: ctx.t("lead.figure.notLinked"),
          },
        ]
      : []),
  ];
}

function speedSignal(lead: Lead, ctx: ReadingContext): FocusSignal {
  const { t, locale, zone } = ctx;
  const label = t("lead.focus.speed");
  if (lead.first_response_at) {
    const span =
      Date.parse(lead.first_response_at) -
      Date.parse(lead.routed_at ?? lead.created_at);
    return {
      key: "speed",
      label,
      value:
        span >= 0
          ? t("lead.figure.respondedIn", { span: formatDuration(span, locale) })
          : t("lead.readings.answered"),
      detail: formatDayMonth(lead.first_response_at, locale, zone),
    };
  }
  if (!allowsReplyClock(lead))
    return { key: "speed", label, value: t("standing.noneYet"), absent: true };
  const wait = firstTouchWait(lead, ctx);
  return {
    key: "speed",
    label,
    value: t("standing.noneYet"),
    absent: true,
    // Keep the wait when the heading already carries a different explanation.
    detail:
      lead.status === "engaged" || lead.assessment_reason
        ? wait.words
        : undefined,
    tone: wait.tone === "neutral" ? undefined : wait.tone,
  };
}

// The score with the factor that put the most on it.
function fitSignal(
  lead: Lead,
  factors: readonly ScoreFactor[] | undefined,
  { t, locale }: ReadingContext,
): FocusSignal {
  if (lead.score_override_reason)
    return {
      key: "fit",
      label: t("lead.ladder.byHand", { label: t("lead.score") }),
      value: formatNumber(lead.score, locale),
    };
  if (unconfirmedReplyScore(lead, factors))
    return {
      key: "fit",
      label: t("lead.score"),
      value: t("lead.focus.unconfirmed"),
      absent: true,
    };
  const top = [...(factors ?? [])]
    .filter((factor) => factor.points > 0)
    .sort((a, b) => b.points - a.points)[0];
  return {
    key: "fit",
    label: t("lead.score"),
    value: formatNumber(lead.score, locale),
    detail: top ? scoreFactorLabel(top.factor, t) : undefined,
  };
}

// Where the lead came from, with the intent the scorer read off that source.
function sourceSignal(
  lead: Lead,
  factors: readonly ScoreFactor[] | undefined,
  { t }: ReadingContext,
): FocusSignal {
  const intent = (factors ?? []).find(
    (factor) =>
      factor.factor === "high_intent_source" ||
      factor.factor === "low_intent_source",
  );
  return {
    key: "source",
    label: t("lead.focus.source"),
    value: addedViaFor(lead, t),
    detail: intent ? scoreFactorLabel(intent.factor, t) : undefined,
  };
}

export type LeadFocusMove =
  | Readonly<{ kind: "none" }>
  | Readonly<{
      kind: "qualify" | "task" | "firstTouch";
      title: string;
      late?: FocusStep["late"];
      sub?: string;
      why?: string;
      // The move is due now and outranks what just came in.
      urgent: boolean;
    }>;

/** What each move is to the reader. A task is open work, not a suggestion. */
export const LEAD_MOVE_SAYS: Readonly<
  Record<Exclude<LeadFocusMove["kind"], "none">, FocusSays | undefined>
> = { qualify: "suggestion", firstTouch: "suggestion", task: undefined };

/**
 * The lead's move: qualify it once it carries the evidence, else its next
 * open task, else the first touch it is still waiting for. A closed lead, or
 * one already touched with nothing planned, has none.
 */
export function leadFocusMove(lead: Lead, ctx: ReadingContext): LeadFocusMove {
  if (lead.archived_at) {
    return { kind: "none" };
  }
  const next = leadNext(lead, ctx);
  if (next.title) {
    return {
      kind: next.qualify ? "qualify" : "task",
      title: next.title,
      late: next.late,
      sub: next.sub,
      why: next.why,
      urgent: next.qualify || next.late !== undefined,
    };
  }
  if (
    lead.first_response_at ||
    nonBuyer(lead) ||
    (lead.assessment_status !== "prospect" &&
      (!allowsReplyClock(lead) ||
        (lead.assessment_status && !firstResponseClock(lead))))
  ) {
    return { kind: "none" };
  }
  const wait = firstTouchWait(lead, ctx);
  return {
    kind: "firstTouch",
    title: ctx.t("lead.focus.firstTouch"),
    urgent: wait.tone !== "neutral",
  };
}
