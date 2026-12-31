// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useEffectEvent, useRef } from "react";
import { focusDropped } from "../../design-system/focushandoff";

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

/**
 * Sends focus to `landing` once an editor has closed whose opener left the page
 * while it was open.
 */
export function useLandingAfter(
  open: boolean,
  landing: () => HTMLElement | null,
): void {
  const land = useEffectEvent(() => {
    if (focusDropped()) landing()?.focus({ preventScroll: true });
  });
  useEffect(() => {
    if (!open) return;
    return () => queueMicrotask(() => land());
  }, [open]);
}
