// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Heading } from "./heading";
import "./masthead.css";

/** The head of a front page. The nameplate is the page's h1; the sub-line is
 *  a sentence, so a screen reader's outline starts at the paper's name. */
export function Masthead({
  earStart,
  earEnd,
  name,
  sub,
  index,
  actions,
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
}>) {
  const hasEar = earStart !== undefined || earEnd !== undefined;
  const hasFoot = index !== undefined || actions !== undefined;
  return (
    <header className="masthead">
      {hasEar && (
        <div className="masthead-ear">
          <div className="masthead-ear-start">{earStart}</div>
          {earEnd !== undefined && (
            <div className="masthead-ear-end">{earEnd}</div>
          )}
        </div>
      )}
      <Heading size="xxlarge" as="h1" className="masthead-name">
        {name}
      </Heading>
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
    </header>
  );
}
