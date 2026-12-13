// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useT } from "../../i18n";
import { leadBandOf } from "../../lib/leadscorebands";
import "./leadscoremark.css";

/**
 * The lead score as three bars: three for Hot, two for Warm, one for Cool and
 * none below. The band word is the accessible name and the hover text. A score
 * under the lowest band draws nothing, so a cold lead carries no mark.
 */
export function LeadScoreMark({ score }: Readonly<{ score: number }>) {
  const t = useT();
  const band = leadBandOf(score);
  if (!band) return null;
  const word = t(band.word);
  return (
    <span className="lead-score-mark" role="img" aria-label={word} title={word}>
      {[1, 2, 3].map((bar) => (
        <i key={bar} data-on={bar <= band.bars ? "" : undefined} />
      ))}
    </span>
  );
}
