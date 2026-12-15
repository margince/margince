// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { AppLink } from "./applink";
import "./indexline.css";

/** One entry of the line: a label and its count, pressed or followed when the caller says so. */
export type IndexEntry = Readonly<{
  key: string;
  label: string;
  count: string | number;
  onPress?: () => void;
  href?: string;
}>;

/** A paper's index. An entry keeps its trailing dot on its line, so a wrap
 *  never opens a line with a dot. */
export function IndexLine({
  label,
  scope,
  entries,
  figure,
}: Readonly<{
  /** What the entries count, for a screen reader. */
  label: string;
  /** What the entries count, printed before them, so their sum is not read as a total of everything. */
  scope?: string;
  entries: readonly IndexEntry[];
  /** A closing figure that is no count of the entries. */
  figure?: ReactNode;
}>) {
  return (
    <ul className="index-line" aria-label={label}>
      {scope !== undefined && (
        <li className="index-line-entry index-line-scope" aria-hidden="true">
          {scope}:
        </li>
      )}
      {entries.map((entry, at) => (
        <li key={entry.key} className="index-line-entry">
          <Entry entry={entry} />
          {(at < entries.length - 1 || figure !== undefined) && <Dot />}
        </li>
      ))}
      {figure !== undefined && (
        <li className="index-line-entry index-line-figure">{figure}</li>
      )}
    </ul>
  );
}

function Dot() {
  return (
    <span className="index-line-dot" aria-hidden="true">
      ·
    </span>
  );
}

function Entry({ entry }: Readonly<{ entry: IndexEntry }>) {
  const words = (
    <>
      {entry.label} <span className="t-num">{entry.count}</span>
    </>
  );
  if (entry.href !== undefined) {
    return (
      <AppLink className="quiet-link" href={entry.href}>
        {words}
      </AppLink>
    );
  }
  if (entry.onPress !== undefined) {
    return (
      <button type="button" className="quiet-link" onClick={entry.onPress}>
        {words}
      </button>
    );
  }
  return <span>{words}</span>;
}
