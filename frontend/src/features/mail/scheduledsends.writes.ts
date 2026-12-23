// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type Mutation,
  useMutation,
  useMutationState,
  useQueryClient,
} from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import { ifMatch } from "../../api/version";
import { undoAction, useToast } from "../../design-system/toast";
import { formatNumber } from "../../format/format";
import { type Translator, useLocale, usePlural, useT } from "../../i18n";
import { isVersionSkewOf, problemMessageOf, unwrap } from "../../lib/problem";
import { readerMoment } from "./scheduledmoment";
import { type ScheduledSend, undoable } from "./scheduledqueue";
import type { Move } from "./scheduledsends.reschedule";

type Removal = Readonly<{ id: string }>;
type FailedMove = Readonly<{ id: string; error: Error }>;
// `from` is the row as it stood, for the toast and its Undo; an undo has none.
type RowMove = Readonly<{
  move: Move;
  from?: ScheduledSend;
  fallbackZone: string;
}>;

const ROW_MOVE = ["scheduled-sends", "row-move"] as const;

/**
 * A message to a new moment, pinned to the version the row was drawn from.
 * `fallbackZone` is stored when the move names no zone.
 */
export async function patchMove(
  { id, version, at, tz, intent }: Move,
  fallbackZone: string,
  t: Translator,
): Promise<ScheduledSend> {
  return unwrap(
    await api.PATCH("/scheduled-sends/{id}", {
      // Through `ifMatch`, not a hand-written header: it is the one spelling of
      // the precondition. `census/rules/if-match-coverage.census.ts` reads the AST for
      // that call, so a second spelling reads to the gate as no precondition.
      params: { path: { id }, ...ifMatch(version) },
      // The zone travels as a name beside the instant. So a message scheduled
      // across a DST boundary arrives at the wall time the rep meant, not an
      // hour either side.
      body: {
        scheduled_at: at,
        scheduled_tz: tz ?? fallbackZone,
        scheduled_intent: intent,
      },
    }),
    t,
  );
}

/** The queue's two writes, and the one sentence a refusal of either becomes. */
export function useQueueWrites(readerZone: string, onDeleted: () => void) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [arrivedId, setArrivedId] = useState<string | undefined>();
  // The refused move the page still names. Kept apart from the mutation so
  // dropping it never detaches a move in flight from its toast and Undo.
  const [failed, setFailed] = useState<FailedMove | undefined>();

  // A move is confirmed by a toast with an undo, not by a dialog.
  // The undo is a second write, so it carries the version the move returned.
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
    mutationFn: ({ move: input, fallbackZone }: RowMove) =>
      patchMove(input, fallbackZone, t),
    onMutate: () => setFailed(undefined),
    onError: (error, { move: input }) => setFailed({ id: input.id, error }),
    // The list is read again first, so the arrival plays at the row's new place.
    onSuccess: async (moved, { from }) => {
      await queryClient.invalidateQueries({ queryKey: ["scheduled-sends"] });
      if (from) said(moved, from);
    },
  });
  // From the cache, so a page opened again still marks the row that moves.
  const movingIds = useMutationState({
    filters: { mutationKey: ROW_MOVE, status: "pending" },
    select: ({ state }: Mutation<ScheduledSend, Error, RowMove>) =>
      state.variables?.move.id,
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
      // The refused move may be the row just deleted; its banner would name nothing on screen.
      setFailed(undefined);
      queryClient.invalidateQueries({ queryKey: ["scheduled-sends"] });
    },
  });

  const moveWithUndo = (input: Move, from: ScheduledSend) =>
    move.mutate({ move: input, from, fallbackZone: readerZone });

  // A 409 on either write means the row on screen is not the row on the server.
  // It already fired, was deleted, or another surface moved it first.
  // All three want a re-read, not a retry against a version that is gone.
  // It is told apart because "reload" is useless advice for a 500.
  const skew =
    isVersionSkewOf(failed?.error) || isVersionSkewOf(remove.error)
      ? t("sched.skew")
      : null;
  // A refused move is said under its own row; the dialog says a refused delete.
  const failedMove = skew === null ? failed : undefined;
  const writeError = failedMove ? problemMessageOf(failedMove.error, t) : null;

  /** Drops what was said about one row: a refused move and the arrival mark. */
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
    writeError,
    arrivedId,
    forget,
  };
}
