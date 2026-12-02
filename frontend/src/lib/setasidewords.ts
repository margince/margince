// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useT } from "../i18n";
import { type RbacObject, useCanMutate, useCanWriteRecord } from "./capability";
import { useMe } from "./session";

/**
 * Whether the signed-in reader may not change this record. False until `/me`
 * answers, so the bar does not flash the view-only words at its owner.
 */
export function useReadsOnly(
  kind: RbacObject,
  record: { readonly writable?: boolean } | undefined,
): boolean {
  const canWrite = useCanWriteRecord(kind, record);
  const known = useMe().data?.authorization !== undefined;
  return known && !canWrite;
}

/**
 * What the Next bar calls its set-aside. Nothing once `/me` names a read seat,
 * since the server refuses that seat the POST. It is kept per reader, so one
 * who may not change the record keeps it.
 */
export function useSetAsideWords(
  viewOnly: boolean,
): Readonly<{ label: string; hint?: string }> | undefined {
  const t = useT();
  const mutable = useCanMutate();
  const known = useMe().data?.authorization !== undefined;
  if (known && !mutable) {
    return undefined;
  }
  return viewOnly
    ? {
        label: t("record.setAside.forMe"),
        hint: t("record.setAside.forMeHint"),
      }
    : { label: t("record.setAside.verb") };
}

/** The Next bar's set-aside for one deferrable move, when the reader has one. */
export function setAsideSnooze(
  defer: Readonly<{ onDefer: () => void; pending: boolean }> | null | undefined,
  words: ReturnType<typeof useSetAsideWords>,
) {
  return defer && words
    ? { onSnooze: defer.onDefer, pending: defer.pending, ...words }
    : undefined;
}
