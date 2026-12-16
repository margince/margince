// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId } from "react";
import { Eyebrow } from "./eyebrow";
import { useMarker } from "./marker";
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
  const marks = useMarker();
  return (
    <section
      ref={marks.ref}
      className="sheet-section marker"
      aria-labelledby={titleId}
    >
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
      {marks.layers}
    </section>
  );
}
