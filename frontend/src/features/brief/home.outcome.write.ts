// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The two writes behind Home's outcome panel: record how a call ended, and
// take it back. Each answers the changed deal row. The row is put into Home's
// cached read at once, and Home is read again behind it.

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useRef } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { dueInstant } from "../../format/calendarday";
import { homeWithDeal, patchHome } from "../../lib/homerows";
import { unwrap } from "../../lib/problem";
import { worklistKey } from "../../lib/workkeys";

type RecordRequest = components["schemas"]["RecordCallOutcomeRequest"];
export type CallOutcome = RecordRequest["outcome"];
export type CallOutcomeResult = components["schemas"]["CallOutcomeResult"];

/** What the seller entered: the outcome and the part of the body it needs. */
export type OutcomeEntry = Readonly<
  Omit<RecordRequest, "item" | "task_id"> & { dealId: string }
>;

/** The outcomes a call can end with, in the order the panel offers them. */
export const UNREACHED = ["no_answer", "voicemail"] as const;
export const REACHED = [
  "meeting_booked",
  "follow_up_set",
  "not_interested",
] as const satisfies readonly CallOutcome[];

/**
 * The moment a day and a clock time name, or a day alone. A day alone is due at
 * its end, which the write reads as a day. Null when the day or the time is not
 * one the seller entered.
 */
export function agreedMoment(
  day: string,
  time: string,
  zone: string,
): Pick<RecordRequest, "at" | "at_has_time"> | null {
  if (day === "") return null;
  try {
    return { at: dueInstant(day, zone, time), at_has_time: time !== "" };
  } catch {
    return null;
  }
}

/** The buyer's window the row names: a time the buyer asked for, as an instant. */
export function buyerWindowOf(
  due: { at: string; has_time: boolean; owner?: string } | null | undefined,
): string | undefined {
  return due?.owner === "buyer" && due.has_time ? due.at : undefined;
}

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

function useApplyAnswer() {
  const client = useQueryClient();
  return async (answer: CallOutcomeResult) => {
    const { deal } = answer;
    await patchHome(client, (home) => (deal ? homeWithDeal(home, deal) : home));
    // Home sits under the Worklist's key, so this reads Home again too.
    void client.invalidateQueries({ queryKey: worklistKey });
  };
}

export function useRecordCallOutcome() {
  const keyOf = useEntryKey();
  const apply = useApplyAnswer();
  return useMutation({
    mutationFn: async (entry: OutcomeEntry) => {
      const { dealId, ...rest } = entry;
      return unwrap(
        await api.POST("/home/call-outcomes", {
          params: { header: { "Idempotency-Key": keyOf(entry) } },
          body: { ...rest, item: { kind: "deal", id: dealId } },
        }),
      );
    },
    onSuccess: (answer) => apply(answer),
  });
}

export function useUndoCallOutcome() {
  const apply = useApplyAnswer();
  return useMutation({
    mutationFn: async (callId: string) =>
      unwrap(
        await api.POST("/home/call-outcomes/undo", {
          params: { header: { "Idempotency-Key": crypto.randomUUID() } },
          body: { call_id: callId },
        }),
      ),
    onSuccess: (answer) => apply(answer),
  });
}
