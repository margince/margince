// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { ReadOnlyValue } from "../design-system/readonlyvalue";
import { formatNumber } from "../format/format";
import { type Locale, type Translator, useLocale, useT } from "../i18n";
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
  | "score_hidden"
  | "score_reason"
  | "score_override_reason"
  | "assessment_status"
  | "qualification_evidence"
>;

export function hideLeadScore(lead: Score) {
  return (
    lead.score_hidden ||
    (!lead.score_override_reason && unconfirmedReplyScore(lead))
  );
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

/** The score with its band and reason, or nothing when this reader may not see it. */
export function leadScoreText(lead: Score, t: Translator, locale: Locale) {
  if (hideLeadScore(lead)) return undefined;
  const band = leadBandOf(lead.score);
  return [
    `${t("lead.potential")} ${formatNumber(lead.score, locale)}/100`,
    band && t(band.word),
    scoreReason(lead, t),
  ]
    .filter(Boolean)
    .join(" · ");
}

export function LeadScoreMark({
  lead,
  showReason,
  tabStop = false,
}: Readonly<{
  lead: Score;
  showReason?: boolean;
  tabStop?: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const label = leadScoreText(lead, t, locale);
  if (!label) return null;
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
          <span>{formatNumber(lead.score, locale)}</span>
        </span>
      </ReadOnlyValue>
      {showReason && <span role="status">{label}</span>}
    </>
  );
}
