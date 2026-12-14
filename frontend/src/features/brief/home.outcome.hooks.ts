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
import { homeWithDeal, homeWithoutDeal, patchHome } from "../../lib/homerows";
import { unwrap } from "../../lib/problem";
import { useViewerId } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import { worklistKey } from "../../lib/workkeys";
import type { CallOutcomeResult, OutcomeEntry } from "./home.outcome.write";
import { forgetOutcome, rememberOutcome } from "./home.outcomelog";

/** An entry and the name of the deal it is for, which the day's list shows. */
export type RecordInput = Readonly<{ entry: OutcomeEntry; dealName: string }>;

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

/**
 * Puts an answer into Home. A changed deal replaces its row. A recorded
 * answer with no row means the deal left the day, so the row is removed.
 */
function useApplyAnswer() {
  const client = useQueryClient();
  return async (answer: CallOutcomeResult) => {
    const { deal, item, status } = answer;
    const gone = !deal && item.kind === "deal" && status === "recorded";
    await patchHome(client, (home) => {
      if (deal) return homeWithDeal(home, deal);
      return gone ? homeWithoutDeal(home, item.id) : home;
    });
    // Home sits under the Worklist's key, so this reads Home again too.
    void client.invalidateQueries({ queryKey: worklistKey });
  };
}

function receiptOf(
  { entry, dealName }: RecordInput,
  answer: CallOutcomeResult,
) {
  if (!answer.receipt) return null;
  const unreached =
    entry.outcome === "no_answer" || entry.outcome === "voicemail";
  return {
    call_id: answer.receipt.call_id,
    deal_id: entry.dealId,
    deal_name: dealName,
    outcome: entry.outcome,
    at: new Date().toISOString(),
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

export function useRecordCallOutcome() {
  const keyOf = useEntryKey();
  const apply = useApplyAnswer();
  const seat = useViewerId();
  const zone = useViewerZone();
  return useMutation({
    mutationFn: async (input: RecordInput) => {
      const { dealId, ...rest } = input.entry;
      return unwrap(
        await api.POST("/home/call-outcomes", {
          params: { header: { "Idempotency-Key": keyOf(input.entry) } },
          body: { ...rest, item: { kind: "deal", id: dealId } },
        }),
      );
    },
    onSuccess: async (answer, input) => {
      if (answer.status === "confirmation_needed") return;
      const receipt = receiptOf(input, answer);
      if (receipt) rememberOutcome(seat, zone, receipt);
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
