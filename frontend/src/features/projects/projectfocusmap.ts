// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The project's Focus card, worked out from one Project360. Each function maps
// served fields to the card's words in one place. So a field the server adds
// for delivery replaces one branch here and nothing in the card.

import type { components } from "../../api/schema";
import type { FocusSignal, FocusStatus } from "../../design-system/focuscard";
import type { StandingDim } from "../../design-system/standingdims";
import { activityDay } from "../../format/activitywhen";
import { formatMoneyWhole, formatNumber } from "../../format/format";
import {
  formatDayMonth,
  formatDayMonthNearYear,
} from "../../format/format.dates";
import type { Words } from "../../i18n";
import type { Project360 } from "./projectsections";
import {
  commitmentsReading,
  phaseTimes,
  projectReading,
  timeUsed,
} from "./projectstanding";
import {
  deliveryVerdict,
  phaseName,
  projectDims,
  projectVerdict,
} from "./projectstanding.words";

type Activity = components["schemas"]["Activity"];

type Ctx = Words & Readonly<{ zone: string; companyZone?: string }>;

/** The keys of the project's signals, which the status line may name. */
export type ProjectSignalKey = "end" | "tasks" | "update" | "won";

export type ProjectFocusStatus = Readonly<{
  status: FocusStatus;
  driving?: ProjectSignalKey;
  // The health job wrote the reading, so the line wears its tag.
  byAI: boolean;
  // What a colleague wrote about their rating.
  note?: string;
  // Nobody has rated delivery, and a rating is the step the card asks for.
  unrated: boolean;
}>;

/**
 * The status line of a project. A rating heads it, a colleague's or the
 * health job's. Else the schedule the dates and tasks support. Else a closed
 * project's close, or where the project is and for how long. An unrated
 * project never heads with "Not assessed": the card asks for the rating.
 */
export function projectFocusStatus(
  view: Project360,
  ctx: Ctx,
): ProjectFocusStatus {
  const reading = projectReading(view);
  if (reading.kind !== "none") {
    const verdict = projectVerdict(view, ctx);
    const byAI = reading.kind === "assessed" && reading.byAI;
    return {
      status: {
        word: verdict.word,
        tone: verdict.tone,
        driver: verdict.sentence,
        writtenBy: verdict.writtenBy,
      },
      byAI,
      note: byAI ? undefined : verdict.note,
      unrated: false,
    };
  }
  const closed = view.project.phase === "closed";
  if (closed) {
    return { status: closedStatus(view, ctx), byAI: false, unrated: false };
  }
  const schedule = deliveryVerdict(view, ctx);
  if (schedule) {
    return {
      status: {
        word: schedule.word,
        tone: schedule.tone,
        driver: schedule.sentence,
        writtenBy: schedule.writtenBy,
      },
      driving: scheduleSignal(schedule.tone, view, ctx.zone),
      byAI: false,
      unrated: true,
    };
  }
  return { status: phaseStatus(view, ctx), byAI: false, unrated: true };
}

// An overrun lights the end, a task overdue the task tile.
function scheduleSignal(
  tone: FocusStatus["tone"],
  view: Project360,
  zone: string,
): ProjectSignalKey | undefined {
  if (tone === "danger") {
    return "end";
  }
  if (tone !== "warning") {
    return undefined;
  }
  return timeUsed(view, zone).kind === "running" ? "tasks" : undefined;
}

function closedStatus(view: Project360, ctx: Ctx): FocusStatus {
  const ended = view.project.ended_at;
  const reason = view.project.closed_reason?.trim();
  const day = ended
    ? ctx.t("project.focus.closedOn", {
        date: formatDayMonthNearYear(
          ended,
          ctx.locale,
          ctx.zone,
          new Date(view.as_of),
        ),
      })
    : undefined;
  return {
    word: phaseName("closed", ctx.t),
    tone: "neutral",
    driver: [day, reason].filter(Boolean).join(" · ") || undefined,
    writtenBy: reason ? "typed" : "deterministic",
  };
}

// No rating and no dates: the phase and the time spent in it are the facts.
function phaseStatus(view: Project360, ctx: Ctx): FocusStatus {
  const phase = view.project.phase;
  const days = phaseTimes(view).get(phase)?.days;
  return {
    word: phaseName(phase, ctx.t),
    tone: "neutral",
    writtenBy: "deterministic",
    driver:
      days === undefined
        ? undefined
        : ctx.plural("project.focus.daysInPhase", days, {
            count: formatNumber(days, ctx.locale),
          }),
  };
}

/**
 * The signals: the planned end against today, the overdue tasks, the last
 * word from the customer and the value won. Where the end, the tasks or the
 * value have nothing to say, the delivery reading on that subject takes the
 * tile. So a new project's card still says what it lacks.
 */
export function projectFocusSignals(
  view: Project360,
  lastInbound: Activity | undefined,
  ctx: Ctx,
): FocusSignal[] {
  const [tasks, time, deals] = projectDims(view, ctx);
  return [
    endSignal(view, ctx) ?? readingSignal("end", time),
    tasksSignal(view, ctx) ?? readingSignal("tasks", tasks),
    updateSignal(lastInbound, ctx),
    wonSignal(view, ctx) ?? readingSignal("won", deals),
  ].filter((signal): signal is FocusSignal => signal !== undefined);
}

// A reading in a signal's place: an unjudged one says nothing is there, so it
// is no figure.
function readingSignal(
  key: ProjectSignalKey,
  dim: StandingDim | undefined,
): FocusSignal | undefined {
  if (!dim || typeof dim.value !== "string" || typeof dim.label !== "string") {
    return undefined;
  }
  const judged = dim.tone !== "neutral";
  return {
    key,
    label: dim.label,
    value: dim.value,
    detail: typeof dim.sub === "string" ? dim.sub : undefined,
    absent: !judged,
    tone: judged ? dim.tone : undefined,
  };
}

function endSignal(view: Project360, ctx: Ctx): FocusSignal | undefined {
  const { t, plural, locale, zone } = ctx;
  const used = timeUsed(view, zone);
  const label = t("project.focus.end");
  const day = (iso: string) =>
    formatDayMonthNearYear(iso, locale, zone, new Date(view.as_of));
  if (used.kind === "noDates") {
    return undefined;
  }
  if (used.kind === "notStarted") {
    return {
      key: "end",
      label,
      value: t("project.standing.notStarted"),
      absent: true,
      detail: t("project.standing.startsOn", { date: day(used.startsOn) }),
    };
  }
  const left = used.total - used.day;
  const closed = view.project.phase === "closed";
  let detail: string | undefined;
  if (!closed && left < 0) {
    detail = plural("project.focus.daysOver", -left, {
      count: formatNumber(-left, locale),
    });
  } else if (!closed) {
    detail =
      left === 0
        ? t("project.focus.endsToday")
        : plural("project.focus.daysLeft", left, {
            count: formatNumber(left, locale),
          });
  }
  return {
    key: "end",
    label,
    value: day(used.endsOn),
    detail,
    tone: closed || used.tone === "success" ? undefined : used.tone,
  };
}

function tasksSignal(view: Project360, ctx: Ctx): FocusSignal | undefined {
  const { t, plural, locale } = ctx;
  const label = t("project.focus.tasks");
  const tasks = commitmentsReading(view);
  if (!tasks) {
    return { key: "tasks", label, value: t("record.notShown"), absent: true };
  }
  if (tasks.open === 0) {
    return undefined;
  }
  const open = plural("standing.open", tasks.open, {
    count: formatNumber(tasks.open, locale),
  });
  if (tasks.overdue === 0) {
    return {
      key: "tasks",
      label,
      value: t("project.focus.noneOverdue"),
      absent: true,
      detail: open,
    };
  }
  return {
    key: "tasks",
    label,
    value: plural("standing.overdue", tasks.overdue, {
      count: formatNumber(tasks.overdue, locale),
    }),
    detail: tasks.firstOverdue ?? open,
    tone: "danger",
  };
}

// The newest thing the customer wrote on the project, from the latest-inbound
// read's own "from them" rule.
function updateSignal(
  lastInbound: Activity | undefined,
  { t, locale, zone }: Ctx,
): FocusSignal | undefined {
  if (!lastInbound) {
    return undefined;
  }
  return {
    key: "update",
    label: t("project.focus.lastFromCustomer"),
    value: activityDay(
      lastInbound.occurred_at,
      lastInbound.occurred_precision,
      locale,
      zone,
      formatDayMonth,
    ),
    detail: lastInbound.subject?.trim() || undefined,
  };
}

function wonSignal(view: Project360, ctx: Ctx): FocusSignal | undefined {
  const label = ctx.t("project.wonDealValue");
  const totals = view.rollups;
  if (!totals) {
    return {
      key: "won",
      label,
      value: ctx.t("record.notShown"),
      absent: true,
    };
  }
  const won = totals.won_deal_value;
  const unpriced = totals.won_deals_unpriced ?? 0;
  // A won deal with no base-currency price is left out of the sum. The tile
  // says how many, or the total would read as the whole.
  const shortfall =
    unpriced > 0
      ? ctx.plural("brief.readings.unpricedCount", unpriced, {
          count: formatNumber(unpriced, ctx.locale),
        })
      : undefined;
  if (!won?.currency || !won.amount_minor) {
    return shortfall
      ? {
          key: "won",
          label,
          value: ctx.t("brief.readings.unpriced"),
          detail: shortfall,
          absent: true,
        }
      : undefined;
  }
  return {
    key: "won",
    label,
    value: formatMoneyWhole(won.amount_minor, won.currency, ctx.locale),
    detail: shortfall,
  };
}
