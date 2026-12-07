// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { StatusBadge } from "../design-system/statusbadge";
import { leadStatusLabel, leadStatusLook } from "../format/leadstatus";
import { useT } from "../i18n";

/** A lead's status as a badge in the reader's words. */
export function LeadStatusBadge({
  status,
  archived,
}: Readonly<{
  status: components["schemas"]["Lead"]["status"];
  archived: boolean;
}>) {
  const t = useT();
  const { kind, dot } = leadStatusLook(status, archived);
  return (
    <StatusBadge kind={kind} label={t(leadStatusLabel(status))} dot={dot} />
  );
}
