// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Voice } from "../design-system/voice";
import type { DealWords } from "../lib/homedealrow";
import "./dealsay.css";

/**
 * A deal row's sentence: Margince's words in the bubble, the buyer's own quoted
 * as plain text.
 */
export function DealSay({
  words: { said, quote },
  inline = false,
  children,
}: Readonly<{
  words: DealWords;
  /** Spans only and no chip, for a row or a card; a detail pane leaves it out. */
  inline?: boolean;
  /** Margince's words as the caller draws them, such as a translated title. */
  children?: ReactNode;
}>) {
  if (!said && !quote) return null;
  if (inline)
    return (
      <span className="deal-say">
        {said && <Voice inline>{children || said}</Voice>}
        {quote && <span className="deal-say-quote">{quote}</span>}
      </span>
    );
  return (
    <div className="deal-say">
      {said && <Voice kind="insight">{children || said}</Voice>}
      {quote && <p className="deal-say-quote">{quote}</p>}
    </div>
  );
}
