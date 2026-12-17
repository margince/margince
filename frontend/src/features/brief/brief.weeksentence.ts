// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { formatNumber } from "../../format/format";
import { type Locale, type PluralBase, pluralKey } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import {
  beforeRecordedHistory,
  figureShown,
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

// A weekly stage change can also be a step back.
function movement(review: WeeklyReview, locale: Locale): Said {
  const moved = review.deals?.find((d) => d.outcome === "moved");
  if (review.counts.deals_moved === 1 && moved?.label && moved.to_stage_label)
    return {
      key: "brief.week.movedNamed",
      values: { name: moved.label, stage: moved.to_stage_label },
    };
  return counted(locale, "brief.week.moved", review.counts.deals_moved);
}

// Closed outcomes lead, then kept promises and responses ahead of meeting volume.
function resultOf(
  review: WeeklyReview,
  figures: WeeklyFigures,
  locale: Locale,
): Said | null {
  const c = review.counts;
  const cites = citable(figures);
  if (cites("won", c.deals_won)) {
    const won = review.deals?.find((d) => d.outcome === "won");
    if (c.deals_won === 1 && won?.label)
      return { key: "brief.week.wonNamed", values: { name: won.label } };
    return counted(locale, "brief.week.won", c.deals_won);
  }
  if (cites("lost", c.deals_lost)) {
    return counted(locale, "brief.week.lost", c.deals_lost);
  }
  if (cites("commitments", c.commitments_kept)) {
    return counted(locale, "brief.week.kept", c.commitments_kept);
  }
  if (cites("leads", c.leads_answered_in_target)) {
    return counted(locale, "brief.week.responses", c.leads_answered_in_target);
  }
  if (cites("moved", c.deals_moved)) {
    return movement(review, locale);
  }
  if (cites("meetings", c.meetings_held)) {
    return counted(locale, "brief.week.met", c.meetings_held);
  }
  if (cites("leads", c.leads_routed)) {
    return counted(locale, "brief.week.leads", c.leads_routed);
  }
  if (
    cites("tasks", c.tasks_completed ?? 0) ||
    cites("tasks", c.tasks_done) ||
    c.proposals_accepted > 0 ||
    c.proposals_rejected > 0
  ) {
    return { key: "brief.week.workRecorded", values: {} };
  }
  const sent = review.daily_activity?.reduce(
    (n, day) => n + day.emails_sent,
    0,
  );
  if (sent) return counted(locale, "brief.week.sent", sent);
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
