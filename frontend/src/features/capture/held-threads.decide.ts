// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import {
  type ToastOptions,
  undoAction,
  useToast,
} from "../../design-system/toast";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import {
  type ThreadAudienceBatchOutcome,
  useThreadAudiences,
} from "../../lib/audienceservice";
import { refusedForGood } from "../../lib/problem";
import {
  nextDecision,
  stillStanding,
  whenNoneStands,
} from "../../lib/threaddecisions";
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

// Holds the region until the reader answers it, so no newer undo replaces it
// and it replaces none.
const REFUSAL: ToastOptions = { tone: "danger", sticky: true };

type Offer = ToastOptions & Readonly<{ label: "common.undo" | "common.retry" }>;
const UNDO: Offer = { label: "common.undo" };
const RETRY: Offer = { label: "common.retry", ...REFUSAL };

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
  // Kept here, because a later call replaces `batch.error`.
  const [refused, setRefused] = useState<unknown>(null);
  const [pending, setPending] = useState({ share: 0, keep: 0 });
  const send = async (
    threads: readonly Target[],
    share: boolean,
  ): Promise<ReadonlySet<string>> => {
    let outcome: ThreadAudienceBatchOutcome;
    const order = nextDecision();
    const side = share ? "share" : "keep";
    // Counted per answer, because the mutation reports only its latest call.
    setPending((now) => ({ ...now, [side]: now[side] + 1 }));
    try {
      outcome = await batch.mutateAsync({
        threads: [...threads],
        share,
        order,
      });
    } catch (caught) {
      setPending((now) => ({ ...now, [side]: now[side] - 1 }));
      setRefused(caught);
      // A refused keep from Undo leaves threads shared and off the list, so
      // the reader gets the same press again, unless it can never succeed.
      if (!share) {
        const notSaved = t("heldThreads.notSaved");
        if (refusedForGood(caught)) {
          toast.show(notSaved, REFUSAL);
        } else {
          offerKeep(notSaved, threads, order, RETRY);
        }
      }
      return new Set<string>();
    }
    setPending((now) => ({ ...now, [side]: now[side] - 1 }));
    setRefused(null);
    const keys = new Set(outcome.decided.map((thread) => thread.thread_key));
    setDecided((before) => new Set([...before, ...keys]));
    offerKeep(
      report(outcome, share),
      unsettled(threads, outcome, share),
      order,
      share ? UNDO : RETRY,
    );
    return keys;
  };
  // Shows a message that offers to keep `threads` private, for as long as that
  // still answers the reader's last decision on one of them.
  const offerKeep = (
    message: string,
    threads: readonly Target[],
    order: number,
    { label, ...options }: Offer,
  ) => {
    if (threads.length === 0) {
      toast.show(message);
      return;
    }
    // Decided again before this one answered. Shown even for a moment, the
    // message would take the place of another thread's live Undo.
    if (stillStanding(order, threads).length === 0) return;
    const id = toast.show(message, {
      ...options,
      action: undoAction(
        t(label),
        () => void send(stillStanding(order, threads), false),
      ),
    });
    whenNoneStands(order, threads, () => toast.dismiss(id));
  };
  const run = async (rows: readonly HeldThread[], share: boolean) => {
    if (rows.length === 0) {
      return new Set<string>();
    }
    return send(
      rows.map((row) => ({
        thread_key: row.thread_key,
        ...(row.on_behalf_of && { on_behalf_of: row.on_behalf_of.user_id }),
      })),
      share,
    );
  };
  return {
    run,
    running: pending.share > 0 ? true : pending.keep > 0 ? false : null,
    error: refused,
    decided,
  };
}

// The threads a message can still offer to keep private: those a share opened,
// or those a keep did not reach. After an Undo, these stay shared and off the list.
function unsettled(
  threads: readonly Target[],
  outcome: ThreadAudienceBatchOutcome,
  share: boolean,
): readonly Target[] {
  const keys = new Set(
    share
      ? outcome.decided
          .filter((thread) => thread.outcome.shared)
          .map((thread) => thread.thread_key)
      : outcome.unfinished,
  );
  return threads.filter((target) => keys.has(target.thread_key));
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
