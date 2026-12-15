// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId } from "react";
import { Card } from "./atoms";
import { Eyebrow } from "./eyebrow";
import "./sheetsection.css";

/** The one frame on a front page, for what reads across or down a grid: the
 *  day's time axis and a table of figures. */
export function SheetBox({ children }: Readonly<{ children: ReactNode }>) {
  return (
    <Card as="div" inset className="sheet-box">
      {children}
    </Card>
  );
}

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
        <SheetBox>{children}</SheetBox>
      ) : (
        <div className="sheet-section-body">{children}</div>
      )}
    </section>
  );
}
