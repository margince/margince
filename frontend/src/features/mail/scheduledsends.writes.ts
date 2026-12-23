// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  useIsMutating,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import { undoAction, useToast } from "../../design-system/toast";
import { formatNumber } from "../../format/format";
import { type Translator, useLocale, usePlural, useT } from "../../i18n";
import { isVersionSkewOf, problemMessageOf, unwrap } from "../../lib/problem";
import { readerMoment } from "./scheduledmoment";
import { type ScheduledSend, undoable } from "./scheduledqueue";
import { type MoveOutcome, settleMoves } from "./scheduledsends.moves";
import type { Move } from "./scheduledsends.reschedule";

type Removal = Readonly<{ id: string }>;
type Failure = Exclude<MoveOutcome, { kind: "moved" }>;
type FailedMove = Readonly<{ id: string; failure: Failure }>;
// `from` is the row as it stood, for the toast and its Undo; an undo has none.
type RowMove = Readonly<{ move: Move; from?: ScheduledSend }>;

const ROW_MOVE = ["scheduled-sends", "row-move"] as const;

/** The line a move that did not end in a new time leaves under its row. */
function failureLine(failure: Failure, t: Translator): string {
  switch (failure.kind) {
    case "refused":
      return problemMessageOf(failure.error, t);
    case "notMoved":
      return t("sched.moveNotMoved");
    case "unconfirmed":
      return t("sched.moveNotConfirmed");
  }
}

/** The queue's two writes, and what the page says when one fails. */
export function useQueueWrites(readerZone: string, onDeleted: () => void) {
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
      move: {
        id: from.id,
        version: moved.version,
        at: from.scheduled_at,
        tz: from.scheduled_tz,
        intent: from.scheduled_intent,
      },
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
    mutationFn: async ({ move: input }: RowMove) => {
      const [outcome] = await settleMoves([input], readerZone, queryClient, t);
      // Thrown, so the app's own handler of failed writes sees a refusal too.
      if (outcome?.kind === "refused") throw outcome.error;
      return outcome ?? { kind: "unconfirmed" as const };
    },
    onMutate: () => setFailed(undefined),
    onError: (error, { move: input }) =>
      setFailed({ id: input.id, failure: { kind: "refused", error } }),
    onSuccess: (outcome, { move: input, from }) => {
      if (outcome.kind !== "moved") {
        setFailed({ id: input.id, failure: outcome });
      } else if (from) {
        said(outcome.send, from);
      }
    },
  });
  const movePending = useIsMutating({ mutationKey: ROW_MOVE }) > 0;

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
      queryClient.invalidateQueries({ queryKey: ["scheduled-sends"] });
    },
  });

  const moveWithUndo = (input: Move, send: ScheduledSend) =>
    move.mutate({ move: input, from: send });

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
    failed && skew === null
      ? {
          id: failed.id,
          line: failureLine(failed.failure, t),
          unconfirmed: failed.failure.kind === "unconfirmed",
        }
      : undefined;

  /** Drops what was said about one row: a failed move and the arrival mark. */
  const forget = () => {
    setFailed(undefined);
    setArrivedId(undefined);
  };

  return {
    movePending,
    remove,
    moveWithUndo,
    skew,
    failedMove,
    arrivedId,
    forget,
  };
}
