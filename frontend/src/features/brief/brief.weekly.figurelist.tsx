// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";

export type FigureRow = Readonly<{
  key: string;
  label: string;
  value: ReactNode;
  /** What the figure rests on, one line under it. */
  caption?: ReactNode;
}>;

/** Figures down one column of the week's page: the name, the figure, and one
 *  caption, so a narrow column never has to fit a table's width. */
export function FigureList({
  title,
  rows,
  testId,
}: Readonly<{
  title?: string;
  rows: readonly FigureRow[];
  testId?: string;
}>) {
  return (
    <div className="brief-weekly-figures" data-testid={testId}>
      {title && (
        <h3 className="brief-weekly-figures-title">
          <span className="sheet-caps">{title}</span>
        </h3>
      )}
      <dl>
        {rows.map((row) => (
          <div key={row.key} className="brief-weekly-figure">
            <dt className="brief-weekly-figure-label">{row.label}</dt>
            <dd className="brief-weekly-figure-value t-num">{row.value}</dd>
            {row.caption && (
              <dd className="brief-weekly-figure-caption t-caption">
                {row.caption}
              </dd>
            )}
          </div>
        ))}
      </dl>
    </div>
  );
}
