// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useT } from "../i18n";
import "./standingcitations.css";

/** One activity a written sentence rests on, opened from under it so a
 *  reader can check the sentence against what was said. */
export type StandingCitation = Readonly<{
  id: string;
  // The kind and day, such as "Email · 25 Nov".
  label: string;
  onOpen?: () => void;
}>;

/** "From" and the records a model's sentence cites, each opening its row. */
export function StandingCitations({
  citations,
}: Readonly<{ citations: readonly StandingCitation[] }>) {
  const t = useT();
  return (
    <p className="standing-citations">
      <span>{t("standing.citations.from")}</span>
      {citations.map((citation) =>
        citation.onOpen ? (
          <button
            key={citation.id}
            type="button"
            className="link-button"
            onClick={citation.onOpen}
          >
            {citation.label}
          </button>
        ) : (
          <span key={citation.id}>{citation.label}</span>
        ),
      )}
    </p>
  );
}
