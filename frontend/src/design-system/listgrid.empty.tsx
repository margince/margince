// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useRef } from "react";
import { useT } from "../i18n";
import { useListFocusHandoff } from "./listfocus";
import type { EmptyCause } from "./listtable.query";

/** None yet with the create verb, or none matching with the Clear that undoes
 *  it. A caller's `line` replaces them, for a view that names its own. */
export function EmptyRow({
  line,
  emptyNote,
  ...sentence
}: EmptySentenceProps & Readonly<{ line?: ReactNode; emptyNote?: ReactNode }>) {
  return (
    <>
      {line ?? <EmptySentence {...sentence} />}
      {/* Under either line: the caller knows which emptiness it explains. */}
      {emptyNote && <p className="lt-empty-note">{emptyNote}</p>}
    </>
  );
}

type EmptySentenceProps = Readonly<{
  unit: string;
  cause: EmptyCause;
  /** The search the rows answer, quoted while it alone narrows them. */
  searched: string;
  /** The scope the count line names ("Sales"), for the sentence of none yet. */
  scope?: string;
  onClear: () => void;
  onClearSearch: () => void;
  /** The verb that makes the first record, offered only while none exists. */
  create?: ReactNode;
}>;

function EmptySentence({
  unit,
  cause,
  searched,
  scope,
  onClear,
  onClearSearch,
  create,
}: EmptySentenceProps) {
  const t = useT();
  switch (cause) {
    case "filtered":
      return (
        <>
          {t("table.noMatches", { unit })}{" "}
          <ClearDial onClear={onClear} label={t("table.clearFilters")} />
        </>
      );
    case "searched":
      return (
        <>
          {t("table.noMatchesSearch", { unit, query: searched })}{" "}
          <ClearDial
            onClear={onClearSearch}
            label={t("table.clearSearch")}
            toSearch
          />
        </>
      );
    case "scoped":
      return t("table.noMatches", { unit });
    case "none":
      return (
        <>
          {scope
            ? t("table.noneIn", { unit, scope })
            : t("table.none", { unit })}
          {create && <> {create}</>}
        </>
      );
  }
}

function ClearDial({
  onClear,
  label,
  toSearch = false,
}: Readonly<{ onClear: () => void; label: string; toSearch?: boolean }>) {
  const button = useRef<HTMLButtonElement>(null);
  useListFocusHandoff(button, toSearch);
  return (
    <button ref={button} type="button" className="lt-linkish" onClick={onClear}>
      {label}
    </button>
  );
}
