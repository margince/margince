// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import { undoAction, useToast } from "../../design-system/toast";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import {
  type ThreadAudienceBatchOutcome,
  useThreadAudiences,
} from "../../lib/audienceservice";
import type { HeldThread } from "./held-threads";

/** What the held list and its review hand a decision to. */
export type HeldDecide = Readonly<{
  /** Resolves with the keys the server decided, and with none on a failure. */
  run: (
    rows: readonly HeldThread[],
    share: boolean,
  ) => Promise<ReadonlySet<string>>;
  /** The answer of the decision on its way, or null when none is. */
  running: boolean | null;
  error: unknown;
  /** The keys decided while the drawer is open, so they leave the list at once. */
  decided: ReadonlySet<string>;
}>;

type Target = Readonly<{ thread_key: string; on_behalf_of?: string }>;

/**
 * One way to share or keep held threads, for one row or a page of them. A
 * stood-in thread names its colleague, so the decision changes their hold.
 *
 * Undo is offered after a share, for the threads that share opened. Keeping
 * them private again puts them back behind the same wall. A keep has no undo:
 * the opposite press would publish the thread, not restore the classifier's say.
 *
 * Each call reports through its own promise. A second press before the first
 * answers must not swallow the first one's toast or undo.
 */
export function useHeldDecision(): HeldDecide {
  const t = useT();
  const toast = useToast();
  const report = useDecisionReport();
  const batch = useThreadAudiences({ invalidate: () => [["held-threads"]] });
  const [decided, setDecided] = useState<ReadonlySet<string>>(new Set());
  const run = async (rows: readonly HeldThread[], share: boolean) => {
    if (rows.length === 0) {
      return new Set<string>();
    }
    const threads: Target[] = rows.map((row) => ({
      thread_key: row.thread_key,
      ...(row.on_behalf_of && { on_behalf_of: row.on_behalf_of.user_id }),
    }));
    let outcome: ThreadAudienceBatchOutcome;
    try {
      outcome = await batch.mutateAsync({ threads, share });
    } catch {
      // The error shows through `error`, beside the list.
      return new Set<string>();
    }
    const keys = new Set(outcome.decided.map((thread) => thread.thread_key));
    setDecided((before) => new Set([...before, ...keys]));
    const opened = threads.filter((target) =>
      outcome.decided.some(
        (thread) =>
          thread.thread_key === target.thread_key && thread.outcome.shared,
      ),
    );
    toast.show(report(outcome, share), {
      action:
        opened.length > 0
          ? undoAction(t("common.undo"), () =>
              batch.mutate({ threads: opened, share: false }),
            )
          : undefined,
    });
    return keys;
  };
  return {
    run,
    running: batch.isPending ? batch.variables.share : null,
    error: batch.error,
    decided,
  };
}

// What the batch did, in one sentence. It counts the threads changed, those a
// colleague's own hold kept hidden, those the server would not touch, and those
// a failure left undone.
function useDecisionReport() {
  const plural = usePlural();
  const { locale } = useLocale();
  return (outcome: ThreadAudienceBatchOutcome, share: boolean) => {
    const count = (n: number) => ({ count: formatNumber(n, locale) });
    const opened = outcome.decided.filter((thread) => thread.outcome.shared);
    const done = share ? opened.length : outcome.decided.length;
    const stillHeld = share ? outcome.decided.length - opened.length : 0;
    return [
      (done > 0 || stillHeld === 0) &&
        plural(
          share ? "heldThreads.shared" : "heldThreads.kept",
          done,
          count(done),
        ),
      stillHeld > 0 &&
        plural("heldThreads.stillHeld", stillHeld, count(stillHeld)),
      outcome.skipped.length > 0 &&
        plural(
          "heldThreads.skipped",
          outcome.skipped.length,
          count(outcome.skipped.length),
        ),
      outcome.unfinished.length > 0 &&
        plural(
          "heldThreads.unfinished",
          outcome.unfinished.length,
          count(outcome.unfinished.length),
        ),
    ]
      .filter(Boolean)
      .join(" ");
  };
}
