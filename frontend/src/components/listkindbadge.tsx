// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Badge } from "../design-system/atoms";
import { useT } from "../i18n";
import type { List } from "../lib/lists.queries";

/**
 * What a list is, in the reader's words rather than the wire's. A Live List
 * keeps itself current, so it wears info's tint. `quiet` drops its breathing
 * dot in a row, where nothing else moves, and wraps a long label.
 */
export function ListKindBadge({
  list,
  quiet = false,
}: Readonly<{ list: Pick<List, "list_type">; quiet?: boolean }>) {
  const t = useT();
  if (list.list_type !== "dynamic") {
    return (
      <Badge job="category" wrap={quiet}>
        {t("lists.kind.shortlist")}
      </Badge>
    );
  }
  return (
    <Badge job="category" tone="info" live={!quiet} wrap={quiet}>
      {t("lists.kind.live")}
    </Badge>
  );
}
