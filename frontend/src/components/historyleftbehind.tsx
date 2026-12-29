// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import type { components } from "../api/schema";
import { formatNumber } from "../format/format";
import { useLocale, usePlural } from "../i18n";

type AuditHistoryEntry = components["schemas"]["AuditHistoryEntry"];

function LeftBehindSentence({ count }: Readonly<{ count: number }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  return plural("history.undo.leftBehind", count, {
    count: formatNumber(count, locale),
  });
}

// What a restore could not bring back, on the restore's own history entry.
export function EntryLeftBehind({
  entry,
}: Readonly<{ entry: Pick<AuditHistoryEntry, "left_behind"> }>) {
  const count = entry.left_behind?.length ?? 0;
  if (count === 0) {
    return null;
  }
  return (
    <span className="t-caption">
      <LeftBehindSentence count={count} />
    </span>
  );
}

// The announcement of a press. The entry it writes shows the same sentence, so
// this one is for screen readers alone.
export function LeftBehindNotice({ count }: Readonly<{ count: number }>) {
  if (count === 0) {
    return null;
  }
  return (
    <p className="sr-only" role="status">
      <LeftBehindSentence count={count} />
    </p>
  );
}

// The count belongs to the record it was produced for: a panel that stays
// mounted while the reader moves to another record shows none of it.
export function useLeftBehind(kind: string, id: string) {
  const record = `${kind}:${id}`;
  const [held, setHeld] = useState({ record, count: 0 });
  return {
    count: held.record === record ? held.count : 0,
    report: (count: number) => setHeld({ record, count }),
  };
}
