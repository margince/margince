// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useIsMutating } from "@tanstack/react-query";
import { type RefObject, useEffect, useRef } from "react";
import { useToast } from "../../design-system/toast";
import { useLocale, useT } from "../../i18n";
import { labelFor } from "../../lib/labelfor";
import { CALL_OUTCOME_KEY } from "./home.outcome.hooks";
import { OUTCOME_WORD } from "./home.outcome.words";
import { useLoggedOutcomes } from "./home.outcomelog";
import type { QueueEntry } from "./home.queue";
import { entryTitle } from "./home.queuelist";

/** The queue entry that follows the finished one, or the one before it at the end. */
function nextAfter(
  shown: readonly QueueEntry[],
  finishedKey: string,
  selected: QueueEntry | undefined,
): QueueEntry | undefined {
  if (selected && selected.key !== finishedKey) return selected;
  const at = shown.findIndex((entry) => entry.key === finishedKey);
  if (at < 0) return shown[0];
  return shown[at + 1] ?? shown[at - 1];
}

/**
 * After a call outcome is recorded and the answer is in Home, the result and the
 * next buyer are said once.
 * They go through the shared toast region, which is the app's live region.
 * Focus goes to the heading of the item now shown if it was lost with the item
 * that left.
 * An outcome already on the day's list when the drawer opens is not said again.
 * Neither is one that was taken back.
 */
export function useAnnounceOutcome(
  shown: readonly QueueEntry[],
  selected: QueueEntry | undefined,
  panel: RefObject<HTMLElement | null>,
) {
  const t = useT();
  const { locale } = useLocale();
  const toast = useToast();
  const entries = useLoggedOutcomes();
  const out = useIsMutating({ mutationKey: CALL_OUTCOME_KEY }) > 0;
  const told = useRef<Set<string> | null>(null);
  // The row can leave a render after its outcome is said, and takes focus then.
  const leaving = useRef<string | null>(null);
  useEffect(() => {
    if (told.current === null) {
      told.current = new Set(entries.map((entry) => entry.call_id));
      return;
    }
    if (out) return;
    const fresh = entries.filter((entry) => !told.current?.has(entry.call_id));
    if (fresh.length === 0) return;
    // Every receipt that arrived is said, oldest first. The toast region
    // queues them, so none replaces another.
    for (const entry of [...fresh].reverse()) {
      told.current.add(entry.call_id);
      leaving.current = `${entry.item_kind}:${entry.item_id}`;
      const outcome = t(labelFor(OUTCOME_WORD, entry.outcome));
      const name = entry.item_name;
      const next = nextAfter(
        shown,
        `${entry.item_kind}:${entry.item_id}`,
        selected,
      );
      toast.show(
        next
          ? t("home.outcome.announce", {
              outcome,
              name,
              next: entryTitle(next, t, locale),
            })
          : t("home.outcome.announceLast", { outcome, name }),
      );
    }
  }, [entries, out, shown, selected, t, locale, toast]);
  useEffect(() => {
    if (out || leaving.current === null || selected?.key === leaving.current)
      return;
    leaving.current = null;
    const here = panel.current;
    if (here && !here.contains(document.activeElement)) {
      here
        .querySelector<HTMLElement>(
          ".work-detail-head h2, .home-focus-empty h2, .daily-drawer-note h2",
        )
        ?.focus();
    }
  }, [entries, out, selected, panel]);
}
