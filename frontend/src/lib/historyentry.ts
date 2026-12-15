// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useRef } from "react";
import { useUrlParams } from "./urlstate";

/**
 * The History entry a record page was opened on, as a channel post links to
 * it. It is an activity, or a record change by its audit row. Spelled as the
 * server's mailcopy.HistoryEntryParam and mailcopy.HistoryChangeParam.
 */
export const ENTRY_PARAM = "entry";
export const CHANGE_PARAM = "change";

const ENTRY_ID = /^[0-9a-f-]{36}$/i;

/** The activity entry the address names, or undefined. */
export function useHistoryEntry(): string | undefined {
  return useEntryParam(ENTRY_PARAM);
}

/** The record change the address names, or undefined. */
export function useHistoryChange(): string | undefined {
  return useEntryParam(CHANGE_PARAM);
}

/** Whether the address names a History entry or change: the page opens on History. */
export function useOpensOnHistory(): boolean {
  const entry = useHistoryEntry();
  const change = useHistoryChange();
  return Boolean(entry || change);
}

function useEntryParam(name: string): string | undefined {
  const [params] = useUrlParams();
  const entry = params.get(name);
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
    // The chronology draws one row per changed field, keyed by its audit row.
    const row = document.querySelector<HTMLElement>(
      `[data-entry="${entry}"], [data-entry^="change:${entry}:"]`,
    );
    if (!row) return;
    shown.current = entry;
    row.scrollIntoView?.({ block: "center" });
    row.focus({ preventScroll: true });
  });
}
