// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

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
  run: (rows: readonly HeldThread[], share: boolean) => void;
  /** The answer of the decision on its way, or null when none is. */
  running: boolean | null;
  error: unknown;
}>;

/**
 * One way to share or keep held threads, for one row or a page of them. A
 * stood-in thread names its colleague, so the decision changes their hold.
 *
 * A share can be undone, because keeping the same threads private puts them
 * back behind the same wall. A keep cannot: the thread was already hidden, and
 * the opposite press would publish it rather than restore the classifier's say.
 */
export function useHeldDecision(): HeldDecide {
  const t = useT();
  const toast = useToast();
  const report = useDecisionReport();
  const batch = useThreadAudiences({ invalidate: () => [["held-threads"]] });
  const run = (rows: readonly HeldThread[], share: boolean) => {
    if (rows.length === 0) {
      return;
    }
    const threads = rows.map((row) => ({
      thread_key: row.thread_key,
      ...(row.on_behalf_of && { on_behalf_of: row.on_behalf_of.user_id }),
    }));
    batch.mutate(
      { threads, share },
      {
        onSuccess: (outcome) =>
          toast.show(report(outcome, share), {
            action: share
              ? undoAction(t("common.undo"), () =>
                  batch.mutate({ threads, share: false }),
                )
              : undefined,
          }),
      },
    );
  };
  return {
    run,
    running: batch.isPending ? batch.variables.share : null,
    error: batch.error,
  };
}

// What the batch did, in one sentence. It counts the threads changed, those a
// colleague's own hold kept hidden, and those the server would not touch.
function useDecisionReport() {
  const plural = usePlural();
  const { locale } = useLocale();
  return (outcome: ThreadAudienceBatchOutcome, share: boolean) => {
    const count = (n: number) => ({ count: formatNumber(n, locale) });
    const decided = outcome.decided.length;
    const stillHeld = share
      ? outcome.decided.filter((thread) => !thread.outcome.shared).length
      : 0;
    return [
      plural(
        share ? "heldThreads.shared" : "heldThreads.kept",
        decided,
        count(decided),
      ),
      stillHeld > 0 &&
        plural("heldThreads.stillHeld", stillHeld, count(stillHeld)),
      outcome.skipped.length > 0 &&
        plural(
          "heldThreads.skipped",
          outcome.skipped.length,
          count(outcome.skipped.length),
        ),
    ]
      .filter(Boolean)
      .join(" ");
  };
}
