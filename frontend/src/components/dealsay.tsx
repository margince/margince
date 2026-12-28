// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { FactLine } from "../design-system/factline";
import { Voice } from "../design-system/voice";
import { VoiceBlock } from "../design-system/voiceblock";
import type { DealWords } from "../lib/homedealrow";
import "./dealsay.css";

/** On the paper an absence is print too, so a row's one line keeps one face. */
export const inPrint = (words: DealWords): DealWords =>
  words.said ? words : { ...words, said: words.plain, plain: undefined };

/**
 * What a row or a detail says. Margince's words are in the bubble and the buyer's
 * own are quoted as plain text. An absence, a fault or a source is quiet text.
 */
export function DealSay({
  words: { said, step = false, plain, quote },
  inline = false,
  follows = false,
  quietQuote = false,
  source,
  label,
  meta,
  children,
}: Readonly<{
  words: DealWords;
  /** Spans only and no chip, for a row or a card; a detail pane leaves it out. */
  inline?: boolean;
  /** The bubble carries on one that stands right above it. */
  follows?: boolean;
  /** The quote is evidence for the words over it, so it is small and muted. */
  quietQuote?: boolean;
  /** The facts of the source, where it stands in for words. */
  source?: readonly string[];
  /** What stands over the words: their heading or a row of badges. */
  label?: ReactNode;
  /** The words' own line under them: their source, when they are due. */
  meta?: ReactNode;
  /** Margince's words as the caller draws them, such as a translated title. */
  children?: ReactNode;
}>) {
  const Quiet = inline ? "span" : "p";
  const Block = inline ? "span" : "div";
  const kind = step ? "suggestion" : "insight";
  const speaks = [said, plain, quote, source, label].some(Boolean);
  if (!speaks) return meta ? <Block className="t-caption">{meta}</Block> : null;
  return (
    <VoiceBlock as={Block} label={label} meta={meta}>
      {said &&
        (inline ? (
          <Voice inline>{children || said}</Voice>
        ) : (
          <Voice kind={kind} follows={follows}>
            {children || said}
          </Voice>
        ))}
      {plain && <Quiet className="deal-say-plain">{plain}</Quiet>}
      {source && (
        <Quiet className="deal-say-plain">
          <FactLine facts={source} />
        </Quiet>
      )}
      {quote && (
        <Quiet className="deal-say-quote" data-quiet={quietQuote || undefined}>
          {quote}
        </Quiet>
      )}
    </VoiceBlock>
  );
}
