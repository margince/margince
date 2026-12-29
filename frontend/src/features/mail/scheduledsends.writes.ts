// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  useMutation,
  useMutationState,
  useQueryClient,
} from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import { undoAction, useToast } from "../../design-system/toast";
import { formatNumber } from "../../format/format";
import { type Translator, useLocale, usePlural, useT } from "../../i18n";
import { SCHEDULED_SENDS_KEY } from "../../lib/activitykeys";
import {
  isVersionSkewOf,
  problemMessageOf,
  problemReferenceOf,
  unwrap,
  writeMayHaveLanded,
} from "../../lib/problem";
import { writtenId } from "../../lib/writtenid";
import { readerMoment } from "./scheduledmoment";
import { type ScheduledSend, undoable } from "./scheduledqueue";
import {
  type MoveOutcome,
  outcomeOf,
  rereadQueue,
  sendMove,
} from "./scheduledsends.moves";
import type { Move } from "./scheduledsends.reschedule";

type Removal = Readonly<{ id: string }>;
type Failure = Exclude<MoveOutcome, { kind: "moved" }>;
type FailedMove = Readonly<{ id: string; failure: Failure }>;
// `from` is the row as it stood, for the toast and its Undo; an undo has none.
type RowMove = Move & Readonly<{ from?: ScheduledSend; fallbackZone: string }>;

const ROW_MOVE = [...SCHEDULED_SENDS_KEY, "row-move"] as const;

/** What the page says of a failed move, under its row and at the page's top. */
function failureWords({ id, failure }: FailedMove, t: Translator) {
  if (failure.kind === "refused") {
    const line = problemMessageOf(failure.error, t);
    return { id, unconfirmed: false, line, banner: line };
  }
  const reference = problemReferenceOf(failure.error, t);
  const referred = (words: string) =>
    reference ? `${words} ${reference}` : words;
  if (failure.kind === "notMoved") {
    const line = referred(t("sched.moveNotMoved"));
    return { id, unconfirmed: false, line, banner: line };
  }
  return {
    id,
    unconfirmed: true,
    line: referred(t("sched.moveNotConfirmed")),
    // Away from its row the message has no time beside it to check.
    banner: referred(t("sched.writeUnconfirmedHow")),
  };
}

/** The row changed or left after the read that said "not moved", so that is out of date. */
function movedSince(
  { id, failure }: FailedMove,
  sends: readonly ScheduledSend[],
): boolean {
  const row = sends.find((send) => send.id === id);
  return failure.kind === "notMoved" && row?.version !== failure.version;
}

/** The queue's two writes, and what the page says of `sends` when one fails. */
export function useQueueWrites(
  sends: readonly ScheduledSend[],
  readerZone: string,
  onDeleted: () => void,
) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [arrivedId, setArrivedId] = useState<string | undefined>();
  // The failed move the page still names. Kept apart from the mutation so
  // dropping it never detaches a move in flight from its toast and Undo.
  const [failed, setFailed] = useState<FailedMove | undefined>();

  // A move is confirmed by a toast with an undo, not by a dialog.
  // The undo is a second write, so it carries the version the move wrote.
  // That keeps it from overwriting a move another surface made in between.
  const undo = (moved: ScheduledSend, from: ScheduledSend) => {
    if (!undoable(from)) {
      toast.show(
        plural("sched.bulkNotMovedBack", 1, { count: formatNumber(1, locale) }),
        {
          tone: "warning",
        },
      );
      return;
    }
    move.mutate({
      id: from.id,
      version: moved.version,
      at: from.scheduled_at,
      tz: from.scheduled_tz,
      intent: from.scheduled_intent,
      fallbackZone: readerZone,
    });
  };
  const said = (moved: ScheduledSend, from: ScheduledSend) => {
    setArrivedId(moved.id);
    toast.show(
      t("sched.moved", { when: readerMoment(moved, readerZone, locale, t) }),
      {
        action: undoable(from)
          ? undoAction(t("sched.undo"), () => undo(moved, from))
          : undefined,
      },
    );
  };

  const move = useMutation({
    mutationKey: ROW_MOVE,
    mutationFn: async (input: RowMove) => {
      const answer = await sendMove(input, input.fallbackZone, t);
      // Thrown, so the app's own handler of failed writes sees a refusal too.
      if (answer.kind === "refused") throw answer.error;
      // Read again before the move ends, so the arrival plays at the row's new
      // place and focus follows it there.
      return outcomeOf(answer, await rereadQueue(queryClient));
    },
    onMutate: () => setFailed(undefined),
    onError: (error, { id }) =>
      setFailed({ id, failure: { kind: "refused", error } }),
    onSuccess: (outcome, { id, from }) => {
      if (outcome.kind !== "moved") {
        setFailed({ id, failure: outcome });
      } else if (from) {
        said(outcome.send, from);
      }
    },
  });
  // From the cache, so a page opened again still marks the row that moves.
  const movingIds = useMutationState({
    filters: { mutationKey: ROW_MOVE, status: "pending" },
    select: ({ state }) => writtenId(state.variables),
  });

  const remove = useMutation({
    mutationFn: async ({ id }: Removal) => {
      unwrap(
        await api.POST("/scheduled-sends/{id}/cancel", {
          params: { path: { id } },
        }),
        t,
      );
    },
    onSuccess: () => {
      onDeleted();
      // The failed move may be the row just deleted; its banner would name nothing on screen.
      setFailed(undefined);
      queryClient.invalidateQueries({ queryKey: SCHEDULED_SENDS_KEY });
    },
    onError: (error) => {
      if (writeMayHaveLanded(error)) {
        queryClient.invalidateQueries({ queryKey: SCHEDULED_SENDS_KEY });
      }
    },
  });

  const moveWithUndo = (input: Move, from: ScheduledSend) =>
    move.mutate({ ...input, from, fallbackZone: readerZone });

  // A 409 on either write means the row on screen is not the row on the server.
  // It already fired, was deleted, or another surface moved it first.
  // All three want a re-read, not a retry against a version that is gone.
  // It is told apart because "reload" is useless advice for a 500.
  const refusal =
    failed?.failure.kind === "refused" ? failed.failure.error : null;
  const skew =
    isVersionSkewOf(refusal) || isVersionSkewOf(remove.error)
      ? t("sched.skew")
      : null;
  // A failed move is said under its own row; the dialog says a refused delete.
  const failedMove =
    failed && skew === null && !movedSince(failed, sends)
      ? failureWords(failed, t)
      : undefined;

  /** Drops what was said about one row: a failed move and the arrival mark. */
  const forget = () => {
    setFailed(undefined);
    setArrivedId(undefined);
  };

  return {
    movingIds,
    remove,
    moveWithUndo,
    skew,
    failedMove,
    arrivedId,
    forget,
  };
}
