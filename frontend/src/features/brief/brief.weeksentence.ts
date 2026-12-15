// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { calendarDay, shiftCalendarDay } from "../../format/calendarday";
import { formatDayLong, formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { startOfDayInZone } from "../../format/timezone";
import {
  type Locale,
  type PluralBase,
  pluralKey,
  useLocale,
} from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useCompanyZone } from "../../lib/companyzone";
import {
  beforeRecordedHistory,
  figureShown,
  nothingRecorded,
  type WeeklyFigure,
  type WeeklyFigures,
  weeklyNumericStatus,
} from "./brief.numeric";
import type { WeeklyReview } from "./brief.queries";
import type { BriefSentence } from "./brief.sentence";

// The weekly Brief's opening sentence, composed from the counts the week was
// frozen with.
//
// Same construction rule as the morning's `briefSentence`, and for the same
// reason: it is built from the very figures the strip below draws, so the
// sentence cannot say something those figures contradict, and no pass has to
// have run before the page can speak. It carries no agent tag — indigo means
// Margince decided, and a client-composed sentence marked that way would claim
// an authorship that is not true.
//
// What it says is fixed by two questions a closed week answers: what moved, and
// what did not finish. The result leads because a rep opening a closed week
// wants the outcome before the debt; the carry follows because it is the part
// that is still theirs on Monday.

type Said = { key: MessageKey; values: Record<string, string> };

/** A count the sentence may cite: non-zero, from a source that measured it. */
function citable(figures: WeeklyFigures) {
  return (figure: WeeklyFigure, count: number) =>
    count > 0 && figureShown(figures[figure]);
}

function counted(locale: Locale, base: PluralBase, count: number): Said {
  return {
    key: pluralKey(locale, base, count),
    values: { count: formatNumber(count, locale) },
  };
}

/**
 * The week's largest movement, as the key naming it and the figure to fill.
 *
 * Ordered by what a week is judged on rather than by magnitude: a won deal
 * outranks a leads figure however many leads there were, because the numbers
 * are not comparable and picking the bigger integer would let twelve routed
 * leads outrank the deal that paid for the quarter.
 */
function resultOf(
  review: WeeklyReview,
  figures: WeeklyFigures,
  locale: Locale,
): Said | null {
  const c = review.counts;
  const cites = citable(figures);
  if (cites("won", c.deals_won)) {
    // THE COUNT, NOT THE MONEY. What the wins were worth is already the Won
    // card's detail line, which gave up its week-on-week delta to carry it
    // (#3898) — and a figure printed twice on one page is two places a reader
    // has to reconcile. The sentence says what the week did; the strip says
    // what it was worth.
    return counted(locale, "brief.week.won", c.deals_won);
  }
  if (cites("lost", c.deals_lost)) {
    return counted(locale, "brief.week.lost", c.deals_lost);
  }
  if (cites("moved", c.deals_moved)) {
    return counted(locale, "brief.week.moved", c.deals_moved);
  }
  if (cites("meetings", c.meetings_held)) {
    return counted(locale, "brief.week.met", c.meetings_held);
  }
  if (cites("leads", c.leads_answered_in_target)) {
    return counted(locale, "brief.week.responses", c.leads_answered_in_target);
  }
  if (cites("leads", c.leads_routed)) {
    return counted(locale, "brief.week.leads", c.leads_routed);
  }
  if (
    cites("tasks", c.tasks_completed ?? 0) ||
    cites("tasks", c.tasks_done) ||
    cites("commitments", c.commitments_kept) ||
    c.proposals_accepted > 0 ||
    c.proposals_rejected > 0
  ) {
    return { key: "brief.week.workRecorded", values: {} };
  }
  return null;
}

/**
 * What the week left behind, or null when it left nothing.
 *
 * A commitment that was due and not kept is the first carry, because the rep
 * said they would do it. Postponed tasks come second: they are older than the
 * week and were already postponed at least once.
 */
function carryOf(
  review: WeeklyReview,
  figures: WeeklyFigures,
  locale: Locale,
): Said | null {
  const c = review.counts;
  const cites = citable(figures);
  const missed = c.commitments_due - c.commitments_kept;
  if (cites("commitments", missed)) {
    return counted(locale, "brief.week.carryPromises", missed);
  }
  if (cites("tasks", c.tasks_carried_over)) {
    return counted(locale, "brief.week.carryTasks", c.tasks_carried_over);
  }
  return null;
}

/**
 * The closed week in one sentence, or null when there is no week to describe.
 *
 * Null on an unread week, deliberately — the same distinction the panel below
 * keeps between a week that was quiet and a read that never landed. A page that
 * said "a quiet week" over a failed read would tell a rep their week was calm
 * on no evidence at all.
 */
export function weekSentence(
  review: WeeklyReview | null | undefined,
  t: (key: MessageKey, values?: Record<string, string>) => string,
  locale: Locale,
): BriefSentence | null {
  if (!review) {
    return null;
  }
  const { figures } = weeklyNumericStatus(
    review.numeric_summary,
    review.leads_withheld,
  );
  // A week before any source began is not a quiet week: nothing measured it.
  if (beforeRecordedHistory(figures)) {
    return { key: "brief.week.beforeHistory", values: {} };
  }
  const result = resultOf(review, figures, locale);
  const carry = carryOf(review, figures, locale);
  if (result === null && carry === null && beforeTheRecords(figures)) {
    return { key: "brief.week.noRecordsYet", values: {} };
  }
  // A week with no result of its own still has a true thing to say. It says the
  // week was quiet — never a manufactured outcome, and never silence, which a
  // reader would take for a page that failed to load.
  const said =
    result === null
      ? { key: "brief.week.quiet" as MessageKey, values: {} }
      : result;
  if (carry === null) {
    return said;
  }
  // ONE SENTENCE, TWO CLAUSES, and the join is a whole key rather than a
  // template that glues two rendered strings together. A translator gets the
  // sentence with both holes in it, which is what lets German put the clauses
  // where German puts them — the same reason the morning stores `.one` and
  // `.oneWithCost` separately instead of appending the cost.
  return {
    key: "brief.week.andCarry",
    values: {
      result: t(said.key, said.values),
      carry: t(carry.key, carry.values),
    },
  };
}

/**
 * A week the deals were first recorded after, or no source was recorded
 * before. With nothing counted in it, it is no quiet week: it has no figure to
 * judge it by.
 */
function beforeTheRecords(figures: WeeklyFigures): boolean {
  const deals = figures.won;
  return (
    nothingRecorded(figures) ||
    (deals.kind === "unrecorded" && deals.since !== undefined)
  );
}

const DAY_MS = 86_400_000;

/**
 * The day the first Weekly with a whole week of records comes out, or null for
 * a week that had records to judge. That week is the first to start on or after
 * the last source began, or after the freeze when no source dates its start.
 */
export function firstFullWeekly(
  review: WeeklyReview,
  zone: string,
  locale: Locale,
): string | null {
  const { figures } = weeklyNumericStatus(
    review.numeric_summary,
    review.leads_withheld,
  );
  const counted =
    resultOf(review, figures, locale) !== null ||
    carryOf(review, figures, locale) !== null;
  if (counted || !beforeTheRecords(figures)) return null;
  const dated = Object.values(figures).flatMap((figure) =>
    figure.kind === "unrecorded" && figure.since ? [figure.since] : [],
  );
  const last =
    dated.sort((a, b) => Date.parse(b) - Date.parse(a))[0] ??
    review.generated_at;
  const days =
    (Date.parse(calendarDay(new Date(last), zone)) -
      Date.parse(review.local_week_start)) /
    DAY_MS;
  const weeks = Math.max(1, Math.ceil(days / 7));
  return shiftCalendarDay(review.local_week_start, 7 * (weeks + 1));
}

const HOUR_MS = 3_600_000;

export type FirstEdition = Readonly<{
  /** "Monday 21 December". */
  date: string;
  /** The week that edition reports on. */
  week: string;
  /** It has come out by now. */
  out: boolean;
}>;

/** The first Weekly with a whole week of records, for a week before them. */
export function useFirstEdition(
  review: WeeklyReview | null | undefined,
): FirstEdition | undefined {
  const zone = useCompanyZone();
  const { locale } = useLocale();
  const now = useNow(HOUR_MS);
  const day = review ? firstFullWeekly(review, zone, locale) : null;
  if (day === null) return undefined;
  return {
    date: formatDayLong(startOfDayInZone(day, zone), locale, zone),
    week: shiftCalendarDay(day, -7),
    out: day <= calendarDay(new Date(now), zone),
  };
}
