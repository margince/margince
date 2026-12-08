// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useRef } from "react";
import { useUrlParams } from "./urlstate";

/**
 * The History entry a record page was opened on, as a channel post links to
 * it. Spelled as the server's mailcopy.HistoryEntryParam.
 */
export const ENTRY_PARAM = "entry";

const ENTRY_ID = /^[0-9a-f-]{36}$/i;

/** The entry the address names, or undefined. */
export function useHistoryEntry(): string | undefined {
  const [params] = useUrlParams();
  const entry = params.get(ENTRY_PARAM);
  return entry && ENTRY_ID.test(entry) ? entry : undefined;
}

/**
 * Scrolls the named entry into view and focuses it, once, as soon as the
 * History that holds it is drawn.
 */
export function useScrollToHistoryEntry(
  entry: string | undefined,
  drawn: boolean,
) {
  const shown = useRef<string | undefined>(undefined);
  useEffect(() => {
    if (!entry || !drawn || shown.current === entry) return;
    const row = document.querySelector<HTMLElement>(`[data-entry="${entry}"]`);
    if (!row) return;
    shown.current = entry;
    row.scrollIntoView?.({ block: "center" });
    row.focus({ preventScroll: true });
  });
}
