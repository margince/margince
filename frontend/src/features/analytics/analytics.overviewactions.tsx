// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Button } from "../../design-system/atoms";
import { formatAnalyticsNumber } from "../../format/format";
import { useLocale } from "../../i18n";
import type {
  ReportingEvaluation,
  ReportingEvidenceRef,
} from "./reporting.model";

// The doors to the records the outlook names, in the order its prose names
// them.
export function OverviewActions({
  evaluation,
  order,
  onEvidence,
  framed = false,
}: Readonly<{
  evaluation: ReportingEvaluation;
  order?: readonly string[];
  onEvidence: (reference: ReportingEvidenceRef) => void;
  // In a column of its own, when no written outlook holds the doors.
  framed?: boolean;
}>) {
  const { locale } = useLocale();
  const candidates = evaluation.overview_actions ?? [];
  const actions = order?.length
    ? [...candidates].sort((a, b) => {
        const rank = (id: string) => {
          const at = order.indexOf(id);
          return at < 0 ? order.length : at;
        };
        return rank(a.id) - rank(b.id);
      })
    : candidates;
  if (!actions.length) return null;
  const doors = actions.map((action) => (
    <Button
      key={action.id}
      variant="link"
      onClick={() => onEvidence(action.evidence)}
    >
      {action.label} ({formatAnalyticsNumber(action.count, locale)})
    </Button>
  ));
  // Alone, the doors take the outlook's column as one quiet row of links.
  return framed ? (
    <div className="analytics-outlook">
      <div className="analytics-outlook-links">{doors}</div>
    </div>
  ) : (
    <>{doors}</>
  );
}
