import { isProjectPhase, PHASE_LABEL } from "../../components/projectform";
import type { StandingDim } from "../../design-system/standingdims";
import type {
  TimelineEvent,
  TimelineGap,
} from "../../design-system/standingtimeline";
import { activityDayNearYear } from "../../format/activitywhen";
import { formatMoneyWhole } from "../../format/format";
import { formatDayMonthNearYear } from "../../format/format.dates";
import type { Translator, Words } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { labelFor } from "../../lib/labelfor";
import type { StandingVerdict } from "../../lib/standingverdict";
import type { ProjectHealthState } from "./projecthealth.queries";
import { phaseMoverSentence } from "./projectphasemover";
import type { Project360 } from "./projectsections";
import {
  commitmentsReading,
  dealsReading,
  type ProjectReading,
  projectReading,
  quietStretch,
  timeUsed,
} from "./projectstanding";
import { type ProjectMoment, projectMoments } from "./projectstanding.timeline";

// The words the Focus card draws for a project, from the readings in
// projectstanding.ts. Dates are drawn in the record's zone.

type Ctx = Words & Readonly<{ zone: string; companyZone?: string }>;

const STATE_WORD: Readonly<Record<ProjectHealthState, MessageKey>> = {
  on_track: "projectHealth.state.onTrack",
  at_risk: "projectHealth.state.atRisk",
  off_track: "projectHealth.state.offTrack",
};

// A day in another year than the record's today says its year.
function dayNearYear(
  iso: string,
  view: Project360,
  ctx: Ctx,
  zone: string = ctx.zone,
): string {
  return formatDayMonthNearYear(iso, ctx.locale, zone, new Date(view.as_of));
}

export function phaseName(phase: string, t: Translator): string {
  return isProjectPhase(phase) ? t(labelFor(PHASE_LABEL, phase)) : phase;
}

// Who judged it and when, so a reading weeks old does not pass for today's.
function assessedSentence(
  reading: Extract<ProjectReading, { kind: "assessed" }>,
  view: Project360,
  ctx: Ctx,
): string {
  const date = dayNearYear(reading.assessedAt, view, ctx);
  return reading.author
    ? ctx.t("project.standing.assessedBy", { date, author: reading.author })
    : ctx.t("project.standing.assessedOn", { date });
}

/** A user's reading as the card's word and sentence; none is never on track. */
export function projectVerdict(view: Project360, ctx: Ctx): StandingVerdict {
  const reading = projectReading(view);
  switch (reading.kind) {
    case "assessed": {
      const word = ctx.t(labelFor(STATE_WORD, reading.state));
      // The health job's note is its reason, the sentence its tag stands by.
      return reading.byAI && reading.note
        ? {
            word,
            sentence: reading.note,
            tone: reading.tone,
            writtenBy: "model",
          }
        : {
            word,
            sentence: assessedSentence(reading, view, ctx),
            note: reading.note,
            tone: reading.tone,
            writtenBy: "deterministic",
          };
    }
    case "withheld":
      return {
        word: ctx.t("state.withheld"),
        tone: "neutral",
        writtenBy: "deterministic",
      };
    default:
      return (
        deliveryVerdict(view, ctx) ?? {
          word: ctx.t("standing.notAssessed"),
          sentence: ctx.t("project.standing.unassessed"),
          tone: "neutral",
          writtenBy: "deterministic",
        }
      );
  }
}

// A count cut at the page is the least it could be, and says so.
function overdueSentence(
  tasks: NonNullable<ReturnType<typeof commitmentsReading>>,
  ctx: Ctx,
): string {
  const count = String(tasks.overdue);
  if (tasks.overdueIsFloor) {
    return ctx.plural("project.verdict.overdueFloor", tasks.overdue, { count });
  }
  return tasks.firstOverdue
    ? ctx.plural("project.verdict.overdueFirst", tasks.overdue, {
        count,
        subject: tasks.firstOverdue,
      })
    : ctx.plural("project.verdict.overdue", tasks.overdue, { count });
}

/**
 * The call nobody wrote, read off the dates and the open tasks. A project
 * with no dates, or whose tasks this reader may not see, gets none: being on
 * schedule is a claim about both.
 */
export function deliveryVerdict(
  view: Project360,
  ctx: Ctx,
): StandingVerdict | undefined {
  const used = timeUsed(view, ctx.zone);
  if (used.kind === "notStarted") {
    return {
      word: ctx.t("project.standing.notStarted"),
      sentence: ctx.t("project.verdict.startsOn", {
        date: dayNearYear(used.startsOn, view, ctx),
      }),
      tone: "neutral",
      writtenBy: "deterministic",
    };
  }
  const tasks = commitmentsReading(view);
  if (used.kind !== "running" || !tasks || view.project.phase === "closed") {
    return undefined;
  }
  if (used.day > used.total) {
    return {
      word: ctx.t("project.verdict.overrunning"),
      sentence: ctx.t("project.verdict.endPassed", {
        date: dayNearYear(used.endsOn, view, ctx),
      }),
      tone: "danger",
      writtenBy: "deterministic",
    };
  }
  if (tasks.overdue > 0) {
    return {
      word: ctx.t("project.verdict.behind"),
      sentence: overdueSentence(tasks, ctx),
      tone: "warning",
      writtenBy: "deterministic",
    };
  }
  const left = used.total - used.day;
  return used.tone === "warning"
    ? {
        word: ctx.t("project.verdict.wrappingUp"),
        sentence:
          left === 0
            ? ctx.t("project.verdict.lastDay")
            : ctx.plural("project.verdict.daysLeft", left, {
                count: String(left),
              }),
        tone: "success",
        writtenBy: "deterministic",
      }
    : {
        word: ctx.t("project.verdict.onSchedule"),
        sentence: ctx.t("project.verdict.dayOf", {
          day: String(used.day),
          total: String(used.total),
        }),
        tone: "success",
        writtenBy: "deterministic",
      };
}

function commitmentsDim(view: Project360, ctx: Ctx): StandingDim {
  const label = ctx.t("project.openTasks");
  const reading = commitmentsReading(view);
  if (!reading) {
    return {
      key: "commitments",
      label,
      value: ctx.t("state.withheld"),
      tone: "neutral",
    };
  }
  const count = String(reading.overdue);
  if (reading.overdue > 0) {
    const ofOpen = ctx.plural("standing.ofOpen", reading.open, {
      count: String(reading.open),
    });
    return {
      key: "commitments",
      label,
      value: reading.overdueIsFloor
        ? ctx.plural("project.standing.overdueFloor", reading.overdue, {
            count,
          })
        : ctx.plural("standing.overdue", reading.overdue, { count }),
      sub: reading.firstOverdue
        ? `${ofOpen} · ${reading.firstOverdue}`
        : ofOpen,
      tone: reading.tone,
    };
  }
  return {
    key: "commitments",
    label,
    value:
      reading.open > 0
        ? ctx.plural("standing.open", reading.open, {
            count: String(reading.open),
          })
        : ctx.t("project.standing.noneOpen"),
    tone: reading.tone,
  };
}

function timeDim(view: Project360, ctx: Ctx): StandingDim {
  const label = ctx.t("project.standing.timeUsed");
  const used = timeUsed(view, ctx.zone);
  if (used.kind === "running") {
    return {
      key: "time",
      label,
      value: ctx.t("project.standing.day", { day: String(used.day) }),
      sub: ctx.t("project.standing.ofDays", {
        total: String(used.total),
        date: dayNearYear(used.endsOn, view, ctx),
      }),
      tone: used.tone,
    };
  }
  if (used.kind === "notStarted") {
    return {
      key: "time",
      label,
      value: ctx.t("project.standing.notStarted"),
      sub: ctx.t("project.standing.startsOn", {
        date: dayNearYear(used.startsOn, view, ctx),
      }),
      tone: "neutral",
    };
  }
  return {
    key: "time",
    label,
    value: ctx.t("project.standing.noDates"),
    tone: "neutral",
  };
}

function dealsDim(view: Project360, ctx: Ctx): StandingDim {
  const label = ctx.t("project.deals.title");
  const reading = dealsReading(view);
  if (!reading) {
    return {
      key: "deals",
      label,
      value: ctx.t("state.withheld"),
      tone: "neutral",
    };
  }
  if (reading.total === 0) {
    return {
      key: "deals",
      label,
      value: ctx.t("project.standing.noDeals"),
      tone: "neutral",
    };
  }
  const counts = { won: String(reading.won), total: String(reading.total) };
  return {
    key: "deals",
    label,
    value: reading.isFloor
      ? ctx.t("project.standing.dealsWonFloor", counts)
      : ctx.t("project.standing.dealsWon", counts),
    sub: reading.openName
      ? ctx.t("project.standing.dealOpen", { name: reading.openName })
      : undefined,
    tone: reading.tone,
  };
}

/** The three rows beside the verdict: Commitments, Time used, Deals. */
export function projectDims(view: Project360, ctx: Ctx): StandingDim[] {
  return [commitmentsDim(view, ctx), timeDim(view, ctx), dealsDim(view, ctx)];
}

function momentTitle(moment: ProjectMoment, ctx: Ctx): string {
  switch (moment.what) {
    case "opened":
      return ctx.t("project.standing.event.opened", {
        phase: phaseName(moment.phase, ctx.t),
      });
    case "signed":
      return ctx.t("project.standing.event.signed");
    case "won":
      return ctx.t("project.standing.event.won", { name: moment.name });
    case "due":
      return moment.subject;
    case "update":
      return moment.subject ?? ctx.t("project.standing.lastUpdate");
    default:
      return ctx.t("project.targetEnd");
  }
}

function momentSub(moment: ProjectMoment, view: Project360, ctx: Ctx): string {
  const date = dayNearYear(
    moment.at,
    view,
    ctx,
    moment.what === "due" ? moment.zone : undefined,
  );
  switch (moment.what) {
    case "opened":
      return `${date} · ${phaseMoverSentence(moment.by, true, ctx.t)}`;
    case "signed":
      return `${date} · ${moment.title}`;
    case "update":
      return ctx.t("project.standing.event.lastUpdate", {
        date: activityDayNearYear(
          moment.occurredAt,
          moment.occurredPrecision,
          ctx.locale,
          ctx.zone,
          new Date(view.as_of),
        ),
      });
    case "won":
      return moment.amountMinor != null && moment.currency
        ? `${date} · ${formatMoneyWhole(moment.amountMinor, moment.currency, ctx.locale)}`
        : date;
    case "due":
      return moment.kind === "late"
        ? ctx.t("project.standing.event.dueLate", { date })
        : ctx.t("project.standing.event.due", { date });
    default:
      return date;
  }
}

export function projectEvents(view: Project360, ctx: Ctx): TimelineEvent[] {
  return projectMoments(view, ctx).map((moment) => ({
    key: moment.key,
    at: moment.at,
    precision: moment.precision,
    kind: moment.kind,
    title: momentTitle(moment, ctx),
    sub: momentSub(moment, view, ctx),
    outcome: moment.what === "won" ? "won" : undefined,
    // The newest update is a filed activity, so its mark is not drawn twice.
    activityIds:
      moment.what === "update"
        ? (view.activities?.data ?? [])
            .filter((row) => row.occurred_at === moment.occurredAt)
            .map((row) => row.id)
        : undefined,
  }));
}

/** The band of silence before today, when nothing was filed for a week. */
export function projectGap(
  view: Project360,
  ctx: Ctx,
): TimelineGap | undefined {
  const quiet = quietStretch(view, ctx.zone);
  if (!quiet) {
    return undefined;
  }
  return {
    from: quiet.at,
    title: ctx.plural("standing.days", quiet.daysAgo, {
      count: String(quiet.daysAgo),
    }),
    sub: ctx.t("project.standing.gapSub"),
  };
}
