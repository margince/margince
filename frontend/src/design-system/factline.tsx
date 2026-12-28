// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "./factline.css";

/**
 * Short facts on one line with a dot between them. Where the line wraps it
 * breaks between two facts, and no line starts or ends with a dot.
 */
export function FactLine({ facts }: Readonly<{ facts: readonly string[] }>) {
  if (facts.length === 0) return null;
  return (
    <span className="fact-line">
      <span className="fact-line-facts">
        {facts.map((fact, index) => (
          <span key={fact} className="fact-line-fact">
            {index > 0 && <span className="fact-line-dot"> · </span>}
            {fact}
          </span>
        ))}
      </span>
    </span>
  );
}
