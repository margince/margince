// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { ReadOnlyValue } from "../design-system/readonlyvalue";
import { formatNumber } from "../format/format";
import { type Translator, useLocale, useT } from "../i18n";
import { unconfirmedReplyScore } from "../lib/leadassessment";
import {
  isEngagementFactor,
  isFitFactor,
  leadBandOf,
  scoreFactorLabel,
} from "../lib/leadscorebands";
import "./leadscoremark.css";

type Score = Pick<
  components["schemas"]["Lead"],
  | "score"
  | "score_reason"
  | "score_override_reason"
  | "assessment_status"
  | "qualification_evidence"
>;

export function hideLeadScore(lead: Score) {
  return !lead.score_override_reason && unconfirmedReplyScore(lead);
}

function scoreReason(lead: Score, t: Translator) {
  if (lead.score_override_reason)
    return t("lead.scoreOverridden", { reason: lead.score_override_reason });
  const factor = lead.score_reason;
  if (!factor)
    return lead.score === 0
      ? t("lead.scoreNoSignals")
      : t("lead.scoreUnavailable");
  const label = scoreFactorLabel(factor, t);
  if (isFitFactor(factor)) return `${t("lead.dims.fit")} · ${label}`;
  if (isEngagementFactor(factor))
    return `${t("lead.dims.engagement")} · ${label}`;
  return label;
}

export function LeadScoreMark({
  lead,
  pendingReason,
  showReason,
  tabStop = false,
}: Readonly<{
  lead: Score;
  pendingReason?: string;
  showReason?: boolean;
  tabStop?: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  if (hideLeadScore(lead)) return null;
  const score = formatNumber(lead.score, locale);
  const band = leadBandOf(lead.score);
  const label = [
    `${t("lead.potential")} ${score}/100`,
    band && t(band.word),
    pendingReason ?? scoreReason(lead, t),
  ]
    .filter(Boolean)
    .join(" · ");
  return (
    <>
      <ReadOnlyValue reason={label} tabStop={tabStop}>
        <span className="lead-score-mark t-num" role="img" aria-label={label}>
          <svg viewBox="0 0 36 36" aria-hidden="true">
            <circle cx="18" cy="18" r="16" />
            <circle
              cx="18"
              cy="18"
              r="16"
              pathLength="100"
              strokeDasharray={`${lead.score} 100`}
            />
          </svg>
          <span>{score}</span>
        </span>
      </ReadOnlyValue>
      {showReason && <span role="status">{label}</span>}
    </>
  );
}
