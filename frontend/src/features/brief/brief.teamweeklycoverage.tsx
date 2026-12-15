// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { formatNumber, formatPercent } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { labelFor } from "../../lib/labelfor";
import { ReportCard } from "./brief.reportcard";
import { FigureList } from "./brief.weekly.figurelist";
import type { TeamWeeklyReview } from "./teamweekly.queries";

type Coverage = NonNullable<TeamWeeklyReview["coverage"]>[number];

/** Whether a section has something to raise, nothing to raise, or was not
 *  measured at all; only the second folds into the agenda's quiet line. */
export type SectionFinding = "raise" | "quiet" | "absent";

/** Record quality is quiet when every count was measured and is zero. */
export function qualityFinding(review: TeamWeeklyReview): SectionFinding {
  const quality = review.quality;
  if (quality === undefined) return "absent";
  const counts = [
    quality.proposals_accepted,
    quality.proposals_rejected,
    quality.auto_change_reversals,
  ];
  return counts.every((count) => count === 0) ? "quiet" : "raise";
}

/** Coverage is quiet when no horizon had the history or basis to be read; a
 *  horizon the reader may not see is still a thing to say. */
export function coverageFinding(review: TeamWeeklyReview): SectionFinding {
  const coverage = review.coverage ?? [];
  if (coverage.length === 0) return "absent";
  const unread = coverage.every(
    (horizon) =>
      horizon.coverage_bp === undefined &&
      horizon.absent !== "not_authorized" &&
      !horizon.replan_recommended,
  );
  return unread ? "quiet" : "raise";
}

/** How well the team kept its records over the week, frozen with it. */
export function TeamQuality({
  review,
}: Readonly<{ review: TeamWeeklyReview }>) {
  const t = useT();
  const { locale } = useLocale();
  const quality = review.quality;
  if (quality === undefined || qualityFinding(review) !== "raise") return null;
  // Absent is "not measured", never zero: an older snapshot did not count.
  const figure = (value: number | undefined) =>
    value === undefined
      ? t("teamweekly.quality.notMeasured")
      : formatNumber(value, locale);
  const cards: [MessageKey, number | undefined][] = [
    ["teamweekly.quality.accepted", quality.proposals_accepted],
    ["teamweekly.quality.rejected", quality.proposals_rejected],
    ["teamweekly.quality.reversals", quality.auto_change_reversals],
  ];
  return (
    <ReportCard title={t("teamweekly.quality.title")}>
      <FigureList
        testId="teamweekly-quality"
        rows={cards.map(([label, value]) => ({
          key: label,
          label: t(label),
          value: figure(value),
        }))}
      />
    </ReportCard>
  );
}

/**
 * Whether the team's open deals covered what the month and the quarter need,
 * always read against the basis it names: the product has no target.
 */
export function TeamCoverage({
  review,
}: Readonly<{ review: TeamWeeklyReview }>) {
  const t = useT();
  const coverage = review.coverage ?? [];
  if (coverageFinding(review) !== "raise") return null;
  return (
    <ReportCard title={t("teamweekly.coverage.title")}>
      {review.replan_recommended && (
        <p className="teamweekly-replan">{t("teamweekly.coverage.replan")}</p>
      )}
      {coverage.map((horizon) => (
        <CoverageRow key={horizon.period_kind} horizon={horizon} />
      ))}
    </ReportCard>
  );
}

const HORIZON_LABEL: Readonly<Record<Coverage["period_kind"], MessageKey>> = {
  month: "teamweekly.coverage.month",
  quarter: "teamweekly.coverage.quarter",
};

const ABSENT_LABEL: Readonly<
  Record<NonNullable<Coverage["absent"]>, MessageKey>
> = {
  insufficient_basis: "forecast.pipelineAbsent.insufficient_basis",
  insufficient_history: "forecast.pipelineAbsent.insufficient_history",
  not_authorized: "teamweekly.coverage.notAuthorized",
};

const BASIS_WORDS: Readonly<
  Record<NonNullable<Coverage["basis"]>, MessageKey>
> = {
  manager_call: "teamweekly.coverage.basis.manager_call",
  historical_median: "teamweekly.coverage.basis.historical_median",
};

const BASIS_WHY: Readonly<Record<NonNullable<Coverage["basis"]>, MessageKey>> =
  {
    manager_call: "forecast.pipelineBasisWhy.manager_call",
    historical_median: "forecast.pipelineBasisWhy.historical_median",
  };

function CoverageRow({ horizon }: Readonly<{ horizon: Coverage }>) {
  const t = useT();
  const { locale } = useLocale();
  const name = t(labelFor(HORIZON_LABEL, horizon.period_kind));
  if (horizon.basis === undefined || horizon.coverage_bp === undefined) {
    return (
      <span className="teamweekly-row">
        <strong>{name}</strong>
        <span className="t-sub">
          {t(labelFor(ABSENT_LABEL, horizon.absent ?? "insufficient_basis"))}
        </span>
      </span>
    );
  }
  const basis = t(labelFor(BASIS_WORDS, horizon.basis));
  return (
    <span className="teamweekly-row">
      <strong>{name}</strong>
      <span>
        {horizon.replan_recommended
          ? t("teamweekly.coverage.atRisk", { basis })
          : t("teamweekly.coverage.holds", { basis })}
      </span>
      <span>
        {t("teamweekly.coverage.percent", {
          percent: formatPercent(horizon.coverage_bp / 10_000, locale),
        })}
      </span>
      <span className="t-sub">{t(labelFor(BASIS_WHY, horizon.basis))}</span>
    </span>
  );
}
