// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { formatNumber } from "../../format/format";
import type { Locale, Translator } from "../../i18n";
import {
  anyUnrecorded,
  beforeRecordedHistory,
  weeklyNumericStatus,
} from "./brief.numeric";
import type { TeamWeeklyReview } from "./teamweekly.queries";

/** The team's closed week in one sentence, each reading against its bar. */
export function teamWeekSentence(
  review: TeamWeeklyReview,
  t: Translator,
  locale: Locale,
): string {
  const counts = review.counts;
  const numeric = weeklyNumericStatus(
    review.numeric_summary,
    review.leads_withheld,
  );
  if (
    counts.reps_counted === 0 ||
    (review.reps_unread ?? 0) > 0 ||
    numeric.partial
  )
    return t(
      counts.reps_counted === 0
        ? "teamweekly.headline.unmeasured"
        : "teamweekly.headline.partial",
    );
  // The clauses quote counts side by side, so one unrecorded source would put
  // a zero that measured nothing beside figures that did.
  if (anyUnrecorded(numeric.figures))
    return t(
      beforeRecordedHistory(numeric.figures)
        ? "brief.week.beforeHistory"
        : "teamweekly.headline.notRecorded",
    );
  const n = (value: number) => formatNumber(value, locale);
  if (
    counts.deals_won ||
    counts.deals_lost ||
    counts.deals_moved ||
    counts.leads_routed
  )
    return t("teamweekly.outcomes", {
      won: n(counts.deals_won),
      lost: n(counts.deals_lost),
      moved: n(counts.deals_moved),
      leads: n(counts.leads_routed),
    });
  if (counts.meetings_held === 0 && counts.commitments_due === 0)
    return t("teamweekly.headline.plain");
  const clauses = [
    counts.meetings_held > 0 &&
      t("teamweekly.meetingRate", {
        done: n(counts.meetings_with_next_step),
        total: n(counts.meetings_held),
      }),
    counts.commitments_due > 0 &&
      t("teamweekly.commitmentRate", {
        done: n(counts.commitments_kept),
        total: n(counts.commitments_due),
      }),
  ];
  return clauses.filter(Boolean).join(" ");
}
