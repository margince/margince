// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Badge } from "../design-system/atoms";
import { useT } from "../i18n";

/**
 * The mark of an archived record beside its name, the same on every list.
 * Neutral: an archived record asks nothing of the reader. `label` names a
 * closer way out of the list, such as a merged lead, in the same look.
 */
export function ArchivedBadge({ label }: Readonly<{ label?: string }>) {
  const t = useT();
  return <Badge job="status">{label ?? t("record.archived")}</Badge>;
}
