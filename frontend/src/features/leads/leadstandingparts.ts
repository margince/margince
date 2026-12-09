// The readings of a lead's Focus card and status ladder, as plain data. They
// hold the date under each rung, the score's rows and the move. Every reading takes the page's one `asOf`, so a test can fix it.

import type { components } from "../../api/schema";
import type { FocusStep } from "../../design-system/focuscard";
import type { StandingDim } from "../../design-system/standingdims";
import {
  activityDay,
  activityIsAhead,
  type OccurredPrecision,
} from "../../format/activitywhen";
import { taskDueOnDay, taskDueZone } from "../../format/calendarday";
import { formatDayMonth, formatSignedNumber } from "../../format/format";
import { daysPast } from "../../format/lateness";
import type { Locale, Translator } from "../../i18n";
import { readerOpens } from "../../lib/standingmarks";
import { promoteEligible, scoreFactorLabel } from "./leadpresentation";
import type { LadderOpenStep } from "./leads.stepper";

type Lead = components["schemas"]["Lead"];
type Activity = components["schemas"]["Activity"];
type ScoreFactor = components["schemas"]["LeadScoreFactor"];
type StatusChange = Pick<
  components["schemas"]["FieldHistoryEntry"],
  "new_value" | "changed_at"
>;

export type ReadingContext = Readonly<{
  t: Translator;
  locale: Locale;
  zone: string;
  // The record zone, which a date-only activity is read in.
  record: string;
  // The instant the page read the lead at.
  asOf: string;
  // Who marked the lead contacted by a status move, once the name is known.
  markedBy?: string | null;
}>;

const LADDER: readonly LadderOpenStep[] = ["new", "contacted", "engaged"];

// The factor names the server's lead scorer writes (`GET /leads/{id}/score`):
// who the lead is, and what they did. Manual signals are neither.
const FIT_FACTORS = new Set([
  "decision_maker_title",
  "high_intent_source",
  "low_intent_source",
]);
const ENGAGEMENT_FACTORS = new Set(["reply", "meeting_held", "meeting_booked"]);

export function isFitFactor(factor: string): boolean {
  return FIT_FACTORS.has(factor);
}

export function isEngagementFactor(factor: string): boolean {
  return ENGAGEMENT_FACTORS.has(factor);
}

/**
 * The day the lead entered each rung it has reached: New on its creation,
 * the others on the newest status change into them. A rung with no recorded
 * change gets no date rather than a guess. The engaged rung falls back on the
 * signal the system moved it on, which is that same moment.
 */
export function ladderDates(
  lead: Lead,
  changes: readonly StatusChange[],
  ctx: ReadingContext,
): Partial<Record<LadderOpenStep, string>> {
  const reached = LADDER.indexOf(lead.status as LadderOpenStep);
  const top = reached < 0 ? LADDER.length - 1 : reached;
  const dates: Partial<Record<LadderOpenStep, string>> = {};
  LADDER.slice(0, top + 1).forEach((step) => {
    const entered = enteredAt(lead, step, changes, ctx);
    if (!entered) {
      return;
    }
    const day = activityDay(
      entered.at,
      entered.precision,
      ctx.locale,
      entered.zone,
      formatDayMonth,
    );
    dates[step] =
      step === lead.status ? ctx.t("lead.ladder.enteredNow", { at: day }) : day;
  });
  return dates;
}

// A rung's date, the zone it is read in and its precision. The signal that
// engaged the lead is read on the record's clock, a day entry by its own date.
function enteredAt(
  lead: Lead,
  step: LadderOpenStep,
  changes: readonly StatusChange[],
  { zone, record }: ReadingContext,
):
  | Readonly<{ at: string; zone: string; precision: OccurredPrecision }>
  | undefined {
  if (step === "new") {
    return { at: lead.created_at, zone, precision: "instant" };
  }
  const newest = changes
    .filter((change) => change.new_value === step)
    .sort((a, b) => Date.parse(b.changed_at) - Date.parse(a.changed_at))[0];
  if (newest) {
    return { at: newest.changed_at, zone, precision: "instant" };
  }
  const evidence = lead.qualification_evidence;
  const signal = evidence?.occurred_at;
  return step === "engaged" && lead.status_set_by === "system" && signal
    ? {
        at: signal,
        zone: record,
        precision: evidence?.occurred_precision ?? "instant",
      }
    : undefined;
}

/**
 * Fit and Engagement beside the score ring: the score's own factors summed by
 * kind, so the rows explain the number rather than add to it. `factors` is
 * undefined while the breakdown is not in hand.
 */
export function leadDims(
  factors: readonly ScoreFactor[] | undefined,
  ctx: ReadingContext,
): StandingDim[] {
  const { t } = ctx;
  return [
    factorDim(
      "fit",
      t("lead.dims.fit"),
      t("lead.dims.fit.peek"),
      factors,
      isFitFactor,
      ctx,
    ),
    factorDim(
      "engagement",
      t("lead.dims.engagement"),
      t("lead.dims.engagement.peek"),
      factors,
      isEngagementFactor,
      ctx,
    ),
  ];
}

function factorDim(
  key: string,
  label: string,
  peekHead: string,
  factors: readonly ScoreFactor[] | undefined,
  belongs: (factor: string) => boolean,
  ctx: ReadingContext,
): StandingDim {
  const { t, locale } = ctx;
  if (!factors) {
    return { key, label, value: t("lead.dims.notRead"), tone: "neutral" };
  }
  const counted = factors.filter((factor) => belongs(factor.factor));
  if (counted.length === 0) {
    return { key, label, value: t("lead.dims.noneCounted"), tone: "neutral" };
  }
  const points = Math.round(
    counted.reduce((sum, factor) => sum + factor.points, 0),
  );
  return {
    key,
    label,
    value: formatSignedNumber(points, locale),
    sub: counted.map((factor) => scoreFactorLabel(factor.factor, t)).join(", "),
    tone: points > 0 ? "success" : points < 0 ? "warning" : "neutral",
    // Each signal with the points it put on the score, so the figure above is
    // the rows below added up.
    peek: {
      head: peekHead,
      items: counted.map((factor) => ({
        key: factor.factor,
        title: scoreFactorLabel(factor.factor, t),
        right: formatSignedNumber(Math.round(factor.points), locale),
      })),
    },
  };
}

/** The soonest meeting booked ahead of `asOf`, if the page holds one. */
export function nextBookedMeeting(
  activities: readonly Activity[],
  asOf: string,
  record: string,
): Activity | undefined {
  const now = Date.parse(asOf);
  return activities
    .filter(
      (row) =>
        row.kind === "meeting" &&
        row.meeting_status === "booked" &&
        readerOpens(row) &&
        activityIsAhead(row.occurred_at, row.occurred_precision, now, record),
    )
    .sort((a, b) => Date.parse(a.occurred_at) - Date.parse(b.occurred_at))[0];
}

type LeadNext = Readonly<{
  title?: string;
  late?: FocusStep["late"];
  sub?: string;
  // The move is to qualify, so the bar carries the Qualify verb.
  qualify: boolean;
  // Open tasks beyond the one the bar names.
  more: number;
}>;

/**
 * The one move the lead asks for: qualify it once an engaged lead carries the
 * evidence qualifying rests on, else its next open task. A closed lead asks
 * for nothing.
 */
export function leadNext(lead: Lead, ctx: ReadingContext): LeadNext {
  const { t, locale, zone } = ctx;
  const tasks = lead.open_task_count ?? 0;
  if (lead.archived_at) {
    return { qualify: false, more: 0 };
  }
  const evidence = lead.qualification_evidence;
  if (lead.status === "engaged" && promoteEligible(lead) && evidence) {
    return {
      title: t("lead.next.ready"),
      late: {
        label: scoreFactorLabel(
          evidence.trigger === "inbound_reply" ? "reply" : evidence.trigger,
          t,
        ),
        tone: "success",
      },
      sub: t("lead.next.readyWhy"),
      qualify: true,
      more: tasks,
    };
  }
  if (!lead.next_task_subject) {
    return { qualify: false, more: tasks };
  }
  const due = lead.next_task_due_at
    ? taskDueOnDay(
        lead.next_task_due_at,
        lead.next_task_due_has_time,
        lead.next_task_due_intent,
        ctx.record,
      )
    : undefined;
  const dueZone = taskDueZone(lead.next_task_due_has_time, zone, ctx.record);
  const late = due
    ? daysPast(Date.parse(due), Date.parse(ctx.asOf)).late
    : false;
  const day = due ? formatDayMonth(due, locale, dueZone) : undefined;
  // A late task's badge names the day it fell due, so no line says it again.
  if (late) {
    return {
      title: lead.next_task_subject,
      late: { label: t("co.next.overdue"), tone: "danger", on: day },
      qualify: false,
      more: Math.max(0, tasks - 1),
    };
  }
  return {
    title: lead.next_task_subject,
    sub: day ? t("co.next.due", { when: day }) : t("co.next.undated"),
    qualify: false,
    more: Math.max(0, tasks - 1),
  };
}
