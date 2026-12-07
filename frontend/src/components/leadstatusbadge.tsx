// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { StatusBadge } from "../design-system/statusbadge";
import { leadStatusKind, leadStatusLabel } from "../format/leadstatus";
import { useT } from "../i18n";

/**
 * A lead's status as a badge in the reader's words. The dot marks the status
 * that waits on the rep.
 */
export function LeadStatusBadge({
  status,
}: Readonly<{ status: components["schemas"]["Lead"]["status"] }>) {
  const t = useT();
  const kind = leadStatusKind(status);
  return (
    <StatusBadge
      kind={kind}
      label={t(leadStatusLabel(status))}
      dot={kind === "attention"}
    />
  );
}
