// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useRef } from "react";
import { Button } from "../design-system/atoms";
import { useListFocusHandoff } from "../design-system/listfocus";
import { openingCase, stable } from "../format/collate";
import { type Translator, useLocale, useT } from "../i18n";
import {
  problemCatalogMessageOf,
  problemReferenceOf,
  problemStatus,
} from "../lib/problem";
import type { ListState } from "./listquery";

/** A list read's failure, by what the reader can do about it. */
export type ReadFailureKind = "dials" | "withheld" | "failed";

/** The filters as one comparable key, the same whatever order they were set in. */
export function filtersKey(filters: Readonly<Record<string, string>>): string {
  return JSON.stringify(
    Object.entries(filters).sort(([a], [b]) => stable(a, b)),
  );
}

/** The filters set apart from how the list opens: what Clear filters takes off. */
function filtersApart(
  filters: Readonly<Record<string, string>>,
  opening: Readonly<Record<string, string>>,
): readonly string[] {
  const keys = new Set([...Object.keys(filters), ...Object.keys(opening)]);
  return [...keys]
    .filter((key) => (filters[key] ?? "") !== (opening[key] ?? ""))
    .sort(stable);
}

/**
 * A 422 refuses the list's own dials (an old link's filter). A 403 does so only
 * under a dial; with none it withholds the list, which a retry cannot change.
 */
function readFailureKind(status: number, dialed: boolean): ReadFailureKind {
  if (status === 422 || (status === 403 && dialed)) return "dials";
  return status === 403 ? "withheld" : "failed";
}

function withheldSentence(t: Translator, unit: string): string {
  return t("table.withheld", { unit });
}

/** What a failed list read puts on the surface, and the filters Clear takes off. */
export function readFailureOf<Row>(
  state: ListState<Row>,
  unit: string,
  t: Translator,
  onClearDials: () => void,
): Readonly<{
  filteredBy: readonly string[];
  withheld?: string;
  problem?: ReactNode;
}> {
  const { query, isError, error, rows, refetch } = state;
  const filteredBy = filtersApart(query.filters, state.initialFilters ?? {});
  if (!isError) return { filteredBy };
  const kind = readFailureKind(
    problemStatus(error),
    query.q !== "" || filteredBy.length > 0,
  );
  // Rows still in hand stay, with the withheld sentence as their failure line.
  if (kind === "withheld" && rows.length === 0) {
    return { filteredBy, withheld: withheldSentence(t, unit) };
  }
  const problem = (
    <ReadFailure
      kind={kind}
      error={error}
      unit={unit}
      onClearDials={onClearDials}
      onRetry={() => refetch()}
    />
  );
  return { filteredBy, problem };
}

export function ReadFailure({
  kind,
  error,
  unit,
  onClearDials,
  onRetry,
}: Readonly<{
  kind: ReadFailureKind;
  error: unknown;
  unit: string;
  onClearDials: () => void;
  onRetry: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const verb = useRef<HTMLButtonElement>(null);
  useListFocusHandoff(verb);
  if (kind === "withheld") {
    return <p>{withheldSentence(t, unit)}</p>;
  }
  // Under refused dials the headline already names the cause. The refusal copy
  // would speak of a record or an action the reader never took.
  const cause =
    kind === "dials" && problemStatus(error) === 403
      ? problemReferenceOf(error, t)
      : problemCatalogMessageOf(error, t);
  return (
    <>
      <p>
        {kind === "dials"
          ? t("table.dialsRefused")
          : openingCase(t("table.failed", { unit }), locale)}
      </p>
      {/* ds:ignore the cause under a headline with its own verb, a composite */}
      {cause && <p className="listquery-cause">{cause}</p>}
      <Button
        ref={verb}
        className="listquery-retry"
        onClick={kind === "dials" ? onClearDials : onRetry}
      >
        {kind === "dials" ? t("table.clearFilters") : t("common.retry")}
      </Button>
    </>
  );
}
