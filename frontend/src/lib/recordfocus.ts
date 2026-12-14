// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type RefObject, useEffect } from "react";
import { coveredByDialog } from "../design-system/dialogfocus";
import { useUrlParams } from "./urlstate";

/** Names the connection, page or rule on the screen a Fix opens. */
export const SYSTEM_RECORD_PARAM = "record";

/**
 * Says whether the address names record `id`. When it does, `row` comes into
 * view and focus once, so a Fix lands on the row it is about. A dialog the
 * reader opened while the row loaded keeps its focus.
 */
export function useRecordFocus(
  row: RefObject<HTMLElement | null>,
  id: string | undefined,
): boolean {
  const [params] = useUrlParams();
  const named = id !== undefined && params.get(SYSTEM_RECORD_PARAM) === id;
  useEffect(() => {
    if (!named) return;
    const target = row.current;
    if (!target || coveredByDialog(target)) return;
    target.scrollIntoView({ block: "center" });
    target.focus({ preventScroll: true });
  }, [named, row]);
  return named;
}
