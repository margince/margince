// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The two writes behind Home's outcome panel: record how a call ended, and take
// it back. Each answers the changed deal row, which goes into Home's cached
// read at once. Home is read again behind it. The receipt is kept from the
// hook's own callback, because a callback given to `mutate` is dropped when the
// panel unmounts while the write is out.

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useRef } from "react";
import { api } from "../../api/client";
import {
  homeWithDeal,
  homeWithoutDeal,
  homeWithoutLead,
  patchHome,
} from "../../lib/homerows";
import { unwrap } from "../../lib/problem";
import { useViewerId } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import { worklistKey } from "../../lib/workkeys";
import type { CallOutcomeResult, OutcomeEntry } from "./home.outcome.write";
import { forgetOutcome, rememberOutcome } from "./home.outcomelog";

/** An entry and the name of the deal or lead it is for, which the day's list shows. */
export type RecordInput = Readonly<{ entry: OutcomeEntry; name: string }>;

/**
 * One Idempotency-Key per entry. The same entry sent again, after a lost
 * answer, carries the same key and makes one call. A changed entry gets its own.
 */
function useEntryKey() {
  const last = useRef<{ body: string; key: string } | null>(null);
  return (entry: OutcomeEntry) => {
    const body = JSON.stringify(entry);
    if (last.current?.body !== body) {
      last.current = { body, key: crypto.randomUUID() };
    }
    return last.current.key;
  };
}

/** Whether the lead the answer holds has left Leads: closed, or turned into a deal. */
function leadLeft(answer: CallOutcomeResult): boolean {
  const status = answer.lead?.status;
  return (
    answer.status === "recorded" &&
    (status === "disqualified" || status === "promoted")
  );
}

/**
 * Puts an answer into Home. A changed deal replaces its row. A recorded
 * answer with no row means the deal left the day, so the row is removed.
 * A lead that was closed or turned into a deal leaves Leads.
 */
function useApplyAnswer() {
  const client = useQueryClient();
  return async (answer: CallOutcomeResult) => {
    const { deal, item, status } = answer;
    const gone = !deal && item.kind === "deal" && status === "recorded";
    await patchHome(client, (home) => {
      if (deal) return homeWithDeal(home, deal);
      if (gone) return homeWithoutDeal(home, item.id);
      return leadLeft(answer) ? homeWithoutLead(home, item.id) : home;
    });
    // Home sits under the Worklist's key, so this reads Home again too.
    void client.invalidateQueries({ queryKey: worklistKey });
  };
}

function receiptOf({ entry, name }: RecordInput, answer: CallOutcomeResult) {
  if (!answer.receipt) return null;
  const unreached =
    entry.outcome === "no_answer" || entry.outcome === "voicemail";
  return {
    call_id: answer.receipt.call_id,
    item_kind: entry.item.kind,
    item_id: entry.item.id,
    item_name: name,
    outcome: entry.outcome,
    at: new Date().toISOString(),
    ...(answer.opened ? { opened_deal_id: answer.opened.deal_id } : {}),
    ...(unreached
      ? {
          attempts: answer.attempts,
          next_at: answer.next_attempt_at ?? undefined,
          next_has_time: answer.next_attempt_has_time,
          propose_email: answer.propose_email,
          window_missed: answer.window_cannot_be_met,
        }
      : {}),
  };
}

/** The write's key, so the drawer can tell that one is still out. */
export const CALL_OUTCOME_KEY = ["home", "call-outcome"] as const;

/** `onRecorded` runs before Home changes, so a panel kept on the call can let go of it first. */
export function useRecordCallOutcome(onRecorded: () => void = () => {}) {
  const keyOf = useEntryKey();
  const apply = useApplyAnswer();
  const seat = useViewerId();
  const zone = useViewerZone();
  return useMutation({
    mutationKey: CALL_OUTCOME_KEY,
    mutationFn: async (input: RecordInput) => {
      return unwrap(
        await api.POST("/home/call-outcomes", {
          params: { header: { "Idempotency-Key": keyOf(input.entry) } },
          body: input.entry,
        }),
      );
    },
    onSuccess: async (answer, input) => {
      if (answer.status === "confirmation_needed") return;
      const receipt = receiptOf(input, answer);
      if (receipt) rememberOutcome(seat, zone, receipt);
      onRecorded();
      await apply(answer);
    },
  });
}

export function useUndoCallOutcome() {
  const apply = useApplyAnswer();
  const seat = useViewerId();
  const zone = useViewerZone();
  return useMutation({
    mutationFn: async (callId: string) =>
      unwrap(
        await api.POST("/home/call-outcomes/undo", {
          params: { header: { "Idempotency-Key": crypto.randomUUID() } },
          body: { call_id: callId },
        }),
      ),
    onSuccess: async (answer, callId) => {
      forgetOutcome(seat, zone, callId);
      await apply(answer);
    },
  });
}
