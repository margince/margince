// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Heading } from "./heading";
import "./masthead.css";

/** The head of a front page. The nameplate is the page's h1, folded into the
 *  ear's folio line when `compact`; the sub-line is a sentence, not a heading. */
export function Masthead({
  earStart,
  earEnd,
  name,
  sub,
  index,
  actions,
  stopPress,
  compact = false,
}: Readonly<{
  /** The date and the edition. */
  earStart?: ReactNode;
  /** A switch between editions, or the picker of whose paper it is. */
  earEnd?: ReactNode;
  name: ReactNode;
  sub?: ReactNode;
  /** An `IndexLine`. */
  index?: ReactNode;
  actions?: ReactNode;
  /** A line under the index that says what changed since the last look. */
  stopPress?: ReactNode;
  compact?: boolean;
}>) {
  const hasFoot = index !== undefined || actions !== undefined;
  const nameplate = (
    <Heading size="xxlarge" as="h1" className="masthead-name">
      {name}
    </Heading>
  );
  return (
    <header className="masthead" data-compact={compact ? "" : undefined}>
      {(compact || earStart !== undefined || earEnd !== undefined) && (
        <div className="masthead-ear">
          <div className="masthead-ear-start">
            {compact && nameplate}
            {earStart}
          </div>
          {earEnd !== undefined && (
            <div className="masthead-ear-end">{earEnd}</div>
          )}
        </div>
      )}
      {!compact && <div className="masthead-plate">{nameplate}</div>}
      {sub !== undefined && <p className="masthead-sub">{sub}</p>}
      {hasFoot && (
        <div className="masthead-foot">
          {index !== undefined && (
            <div className="masthead-index">{index}</div>
          )}
          {actions !== undefined && (
            <div className="masthead-actions">{actions}</div>
          )}
        </div>
      )}
      {stopPress && <div className="masthead-stop">{stopPress}</div>}
    </header>
  );
}
