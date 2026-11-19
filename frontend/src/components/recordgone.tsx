// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A record address that opens no record. A missing record and one outside the
// reader's row scope both answer 404, so the sentence names both. The way on is
// the record's list, since no retry can make the record appear.

import { Button, EmptyState } from "../design-system/atoms";
import { useT } from "../i18n";
import { navigate } from "../lib/router";

// Each record kind's list. An offer has none of its own; it is reached from
// its deal.
const LIST_OF = {
  contact: "contacts",
  company: "companies",
  lead: "leads",
  deal: "deals",
  project: "projects",
  offer: "deals",
} as const;

export type GoneRecordKind = keyof typeof LIST_OF;

export function RecordGone({ kind }: Readonly<{ kind: GoneRecordKind }>) {
  const t = useT();
  const list = LIST_OF[kind];
  return (
    <EmptyState>
      <p>{t(`record.gone.${kind}`)}</p>
      <Button variant="link" onClick={() => navigate({ screen: list })}>
        {t("record.gone.back", { list: t(`nav.${list}`) })}
      </Button>
    </EmptyState>
  );
}
