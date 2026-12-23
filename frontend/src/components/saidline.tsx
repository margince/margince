// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Voice } from "../design-system/voice";
import type { Said } from "../lib/writtenby";
import "./saidline.css";

/**
 * A record's one sentence: a model's words in the bubble, any other words as
 * plain text in the type around them.
 */
export function SaidLine({
  said,
  className = "",
  phrasing = false,
  inline = false,
  wide = false,
  children,
}: Readonly<{
  said: Said;
  /** The same words where the caller draws them, such as a translated title. */
  children?: ReactNode;
  className?: string;
  /** Spans only, for a line inside a button, a link or another span. */
  phrasing?: boolean;
  /** The bubble without its chip. */
  inline?: boolean;
  wide?: boolean;
}>) {
  if (!said.text) return null;
  const words = children ?? said.text;
  const Plain = phrasing ? "span" : "p";
  if (!said.voice)
    return <Plain className={`said-line ${className}`.trim()}>{words}</Plain>;
  const Box = phrasing ? "span" : "div";
  return (
    <Box className={`said-line said-line-voiced ${className}`.trim()}>
      {said.before && <span>{said.before}</span>}
      {inline ? (
        <Voice inline>{words}</Voice>
      ) : (
        <Voice as={phrasing ? "span" : "p"} kind="insight" wide={wide}>
          {words}
        </Voice>
      )}
    </Box>
  );
}
