// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { AppLink } from "../../design-system/applink";
import { useLocale, useT } from "../../i18n";
import { metricOf } from "./analytics.overview.readings";
import { useProgressDoor } from "./progress.links";
import {
  type ReportingEvaluation,
  type ReportingSelection,
  reportingCompactAmount,
} from "./reporting.model";
import { ComparisonState } from "./reporting.targetcomparison";

/**
 * The one line under Sales won: the goal it is read against, with the door to
 * Progress when the goal is the sales goals. A goal that cannot be compared
 * says why, with its fix, in place.
 */
export function HeroAside({
  evaluation,
  onApply,
  targetSetup,
}: Readonly<{
  evaluation: ReportingEvaluation;
  onApply: (selection: ReportingSelection) => void;
  // Who can set the goal, for a quarter that has none.
  targetSetup: ReactNode;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const progress = useProgressDoor(evaluation.context.scope);
  const forecast = metricOf(evaluation, "forecast_landing");
  if (forecast?.coverage.withheld) return null;
  const comparison = forecast?.target_comparison;
  if (comparison?.status === "no_target") return targetSetup;
  const wonAgainstGoal =
    comparison?.status === "fx_missing" &&
    comparison.target != null &&
    comparison.won != null;
  if (
    comparison?.status === "compared" ||
    comparison?.status === "target_reached" ||
    wonAgainstGoal
  ) {
    const { currency } = evaluation.context;
    // A goal summed from the sales goals is no stored target, and Progress
    // reads the same sum month by month.
    const door = comparison.target_id == null ? progress : undefined;
    return (
      <span>
        {comparison.status === "target_reached"
          ? t("reporting.compare.reached")
          : t("analytics.hero.ofTarget", {
              target: reportingCompactAmount(
                comparison.target,
                currency,
                currency,
                locale,
              ),
            })}
        {door && (
          <>
            {" · "}
            <AppLink href={door.href}>{t(door.label)}</AppLink>
          </>
        )}
      </span>
    );
  }
  return comparison ? (
    <ComparisonState comparison={comparison} onApply={onApply} compact />
  ) : null;
}

/**
 * What Sales won rests on, on the goal line under its bar: what is still to
 * win and the same point of the period before. Every figure is
 * the server's; the page only formats.
 */
export function HeroFacts({
  evaluation,
  charts,
}: Readonly<{
  evaluation: ReportingEvaluation;
  // The chart read, once it answered: the period before is read off its trend.
  charts: ReportingEvaluation | undefined;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const forecast = metricOf(evaluation, "forecast_landing");
  // A withheld forecast hides every fact, the period before included.
  if (forecast?.coverage.withheld) return null;
  const comparison = forecast?.target_comparison;
  const { currency } = evaluation.context;
  const money = (value: number | undefined) =>
    reportingCompactAmount(value, currency, currency, locale);
  const compared = comparison?.status === "compared" ? comparison : undefined;
  const prior = priorOf(charts);
  const facts = [
    compared &&
      t("analytics.hero.remaining", { amount: money(compared.remaining) }),
    charts &&
      prior &&
      t("analytics.hero.prior", {
        amount: reportingCompactAmount(
          prior.value,
          prior.unit,
          currency,
          locale,
        ),
      }),
  ].filter((fact): fact is string => Boolean(fact));
  return facts.map((fact) => <span key={fact}>{fact}</span>);
}

// The same elapsed point of the period before, read off the trend's own
// comparison series. Both values are the server's. No partial period is set
// against a whole one, and nothing is subtracted here.
function priorOf(
  evaluation: ReportingEvaluation | undefined,
): Readonly<{ value: number; unit: string }> | undefined {
  const trend = evaluation?.charts.find(
    (chart) => chart.kind === "bookings_trend",
  );
  if (trend?.coverage.status !== "ok" || !trend.comparison_interval)
    return undefined;
  const last = trend.points.at(-1)?.comparison;
  return last == null ? undefined : { value: last, unit: trend.unit };
}
