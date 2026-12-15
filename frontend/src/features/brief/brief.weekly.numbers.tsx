// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Disclosure } from "../../design-system/atoms";
import { SheetSection } from "../../design-system/sheetsection";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import type { weeklyNumericStatus } from "./brief.numeric";
import type { WeeklyReview } from "./brief.queries";
import { FiguresTable, HeadlineFigures } from "./brief.weekly.figures";
import { ScorecardPanel } from "./brief.weekly.scorecard";
import { WeeklyWorkings } from "./brief.weekly.workings";

type Numeric = ReturnType<typeof weeklyNumericStatus>;

/**
 * The week's figures as one column: the four it is judged by, then the
 * scorecard and every figure beside the week before, behind one opener.
 */
export function YourNumbers({
  review,
  numeric,
}: Readonly<{ review: WeeklyReview; numeric: Numeric }>) {
  const t = useT();
  return (
    <SheetSection title={t("brief.weekly.numbers")}>
      <HeadlineFigures review={review} figures={numeric.figures} />
      <Disclosure summary={t("brief.report.breakdown")}>
        <div className="brief-weekly-breakdown">
          {scorecardRows(review) && (
            <ScorecardPanel
              scorecard={review.scorecard}
              meetingsWithheld={review.meetings_withheld}
            />
          )}
          <FiguresTable review={review} figures={numeric.figures} />
          <WeeklyWorkings counts={review.counts} figures={numeric.figures} />
        </div>
      </Disclosure>
      <FiguresFootnote partial={numeric.partial} basis={numeric.basis} />
    </SheetSection>
  );
}

/** Whether the week carries a scorecard with a block to show. */
function scorecardRows(review: WeeklyReview): boolean {
  const card = review.scorecard;
  return Boolean(card && (card.lead || card.deal));
}

/**
 * What the figures rest on, behind its own opener. A partial read stays in
 * view: it changes how far the figures can be trusted.
 */
function FiguresFootnote({
  partial,
  basis,
}: Readonly<{ partial: boolean; basis: MessageKey }>) {
  const t = useT();
  return (
    <>
      {partial && (
        <p className="t-caption brief-report-footnote">
          {t("brief.weekly.numericPartial")}
        </p>
      )}
      <Disclosure summary={t("brief.report.howCounted")}>
        <p className="t-caption brief-report-footnote">
          {t("brief.weekly.basis")} {t(basis)}
        </p>
      </Disclosure>
    </>
  );
}
