// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A saved assessment is history: the reader opens it by its date, so it never
// reads as the row's current reason.

import type { components } from "../../api/schema";
import { Badge } from "../../design-system/atoms";
import { formatDayMonthNearYear } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import { useViewerZone } from "../../lib/viewerzone";

type WorklistDealVerdict = components["schemas"]["WorklistDealVerdict"];

/** The assessment once opened: how the deal stood, and the saved sentence. */
export function VerdictLine({
  verdict,
}: Readonly<{ verdict: WorklistDealVerdict | undefined }>) {
  const t = useT();
  if (!verdict) return null;
  return (
    <p className="worklist-row-verdict" role="status">
      {verdict.standing && (
        <Badge>{t(`worklist.verdict.${verdict.standing}` as const)}</Badge>
      )}
      <span>{verdict.line}</span>
    </p>
  );
}

// The date tells a reading from this morning apart from one last week. A
// verdict sent without an instant names no date.
export function useAssessmentLabel(verdict: WorklistDealVerdict): string {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  return verdict.as_of
    ? t("worklist.verdict.earlierOn", {
        date: formatDayMonthNearYear(verdict.as_of, locale, zone, new Date()),
      })
    : t("worklist.verdict.believes");
}
