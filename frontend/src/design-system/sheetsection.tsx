// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId } from "react";
import { Eyebrow } from "./eyebrow";
import "./sheetsection.css";

/** A section of a front page, parted by a rule and not a box: stories, a strip
 *  of time and a table of figures alike. */
export function SheetSection({
  title,
  action,
  children,
}: Readonly<{
  title: string;
  /** A quiet verb at the head's end, such as "All tasks". */
  action?: ReactNode;
  children: ReactNode;
}>) {
  const titleId = useId();
  return (
    <section className="sheet-section" aria-labelledby={titleId}>
      <div className="sheet-section-head">
        <Eyebrow
          as="h2"
          id={titleId}
          className="sheet-section-title"
          action={action}
        >
          <span className="sheet-caps">{title}</span>
        </Eyebrow>
      </div>
      <div className="sheet-section-body">{children}</div>
    </section>
  );
}
