// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Button } from "../design-system/atoms";
import { openingCase, stable } from "../format/collate";
import { useLocale, useT } from "../i18n";
import { problemCatalogMessageOf } from "../lib/problem";

/** A list read's failure, by what the reader can do about it. */
export type ReadFailureKind = "dials" | "withheld" | "failed";

/** The filters as one comparable key, the same whatever order they were set in. */
export function filtersKey(filters: Readonly<Record<string, string>>): string {
  return JSON.stringify(
    Object.entries(filters).sort(([a], [b]) => stable(a, b)),
  );
}

/**
 * A 422 refuses the list's own dials (an old link's filter). A 403 does so only
 * under a dial; with none it withholds the list, which a retry cannot change.
 */
export function readFailureKind(
  status: number,
  dialed: boolean,
): ReadFailureKind {
  if (status === 422 || (status === 403 && dialed)) return "dials";
  return status === 403 ? "withheld" : "failed";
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
  if (kind === "withheld") {
    return <p>{t("table.withheld", { unit })}</p>;
  }
  const cause = problemCatalogMessageOf(error, t);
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
        className="listquery-retry"
        onClick={kind === "dials" ? onClearDials : onRetry}
      >
        {kind === "dials" ? t("table.clearFilters") : t("common.retry")}
      </Button>
    </>
  );
}
