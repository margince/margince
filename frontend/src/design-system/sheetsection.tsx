// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId } from "react";
import { Card } from "./atoms";
import { Eyebrow } from "./eyebrow";
import "./sheetsection.css";

/** A section of a front page, parted by a rule and not a box; `boxed` frames a
 *  table of figures, which reads down its columns. */
export function SheetSection({
  title,
  action,
  boxed,
  children,
}: Readonly<{
  title: string;
  /** A quiet verb at the head's end, such as "All tasks". */
  action?: ReactNode;
  boxed?: boolean;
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
      {boxed ? (
        <Card as="div" inset className="sheet-section-box">
          {children}
        </Card>
      ) : (
        <div className="sheet-section-body">{children}</div>
      )}
    </section>
  );
}
