// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useReducer, useRef, useState } from "react";

/**
 * Stores what an open editor saves, then settles the reads it changes. After a
 * refusal they settle when the editor closes: a refetch under it could take
 * away the row that holds the editor, with the text and the reason in it.
 */
export function useSettledWrite(open: boolean) {
  const editor = useRef<{ owed?: () => unknown } | null>(null);
  useEffect(() => {
    if (!open) return;
    const opened: { owed?: () => unknown } = {};
    editor.current = opened;
    return () => {
      editor.current = null;
      opened.owed?.();
    };
  }, [open]);
  return async (
    write: () => Promise<unknown>,
    settle: () => Promise<unknown>,
  ): Promise<void> => {
    try {
      await write();
    } catch (error) {
      if (editor.current) {
        editor.current.owed = settle;
      } else {
        // The page was left before the answer came.
        void settle();
      }
      throw error;
    }
    if (editor.current) editor.current.owed = undefined;
    await settle();
  };
}

export type ReportOpen = (open: boolean) => void;

/** Whether any editor under this component is open, and what each reports to. */
export function useOpenEdits(): readonly [boolean, ReportOpen] {
  const [count, report] = useReducer(
    (held: number, open: boolean) => held + (open ? 1 : -1),
    0,
  );
  return [count > 0, report];
}

/** Reports an editor as open until it closes or leaves the page. */
export function useReportOpen(open: boolean, report?: ReportOpen): void {
  useEffect(() => {
    if (!open) return;
    report?.(true);
    return () => report?.(false);
  }, [open, report]);
}

/** `value` as it was when `held` turned true, for as long as it stays true. */
export function useHeldWhile<Value>(held: boolean, value: Value): Value {
  const [kept, setKept] = useState(() => value);
  if (!held && !Object.is(kept, value)) {
    setKept(() => value);
  }
  return held ? kept : value;
}
