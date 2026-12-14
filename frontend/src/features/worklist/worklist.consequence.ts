// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The one consequence a row still says: a legal deadline that may pass.

import type { T } from "../../lib/worklistcopy";
import type { WorklistItem } from "../../lib/worklisttypes";

/**
 * The warning for a row whose legal deadline is at risk, or null. Every other
 * consequence is a prediction its row's own event and date already imply.
 */
export function consequenceLine(item: WorklistItem, t: T): string | null {
  return item.consequence === "legal_deadline_missed"
    ? t("worklist.consequence.legal_deadline_missed")
    : null;
}
