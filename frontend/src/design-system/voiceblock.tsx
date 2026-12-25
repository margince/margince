// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import "./voice.css";

type Block = Readonly<{
  /** `span` where the block stands in a link, a button or a line. */
  as?: "div" | "span" | "li";
  /** What stands over the bubble: a heading, a label, a row of badges. */
  label?: ReactNode;
  /** The bubble's own line under it: its source, its date, when it is due. */
  meta?: ReactNode;
  /** The label stands before the bubble, on its line, instead of over it. */
  beside?: boolean;
  /** The bubble, or several, or a bubble and the quote it rests on. */
  children: ReactNode;
}>;

// A list of blocks, each an `li` with its own label and meta.
type List = Readonly<{
  as: "ul";
  label?: never;
  meta?: never;
  beside?: never;
  children: ReactNode;
}>;

/**
 * The space around a `Voice`, for every place that draws one: 8 from its label
 * and from the next bubble or quote, 4 to its meta line. The holder keeps 16 to
 * the buttons, the rule or the block after it.
 */
export function VoiceBlock({
  as: Element = "div",
  label,
  meta,
  beside = false,
  children,
}: Block | List) {
  const Part = Element === "span" ? "span" : "div";
  return (
    <Element className="voice-block" data-beside={beside || undefined}>
      {label && <Part className="voice-block-label">{label}</Part>}
      {children}
      {meta && <Part className="voice-block-meta t-caption">{meta}</Part>}
    </Element>
  );
}
