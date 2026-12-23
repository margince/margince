// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  useIsMutating,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { undoAction, useToast } from "../../design-system/toast";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { ScheduleFields } from "./composeschedule";
import { messageZone, readerMoment } from "./scheduledmoment";
import { type ScheduledSend, undoable } from "./scheduledqueue";
import { type MoveOutcome, settleMoves } from "./scheduledsends.moves";
import type { Move } from "./scheduledsends.reschedule";

/**
 * The zone one choice is read in: the one every message shares, else the
 * reader's. `mixed` says the messages were set in more than one.
 */
export function sharedZone(
  sends: readonly ScheduledSend[],
  readerZone: string,
): Readonly<{ zone: string; mixed: boolean }> {
  const zones = new Set(sends.map((send) => messageZone(send, readerZone)));
  const [only] = zones;
  return zones.size === 1 && only !== undefined
    ? { zone: only, mixed: false }
    : { zone: readerZone, mixed: zones.size > 1 };
}

/** A message as it was and as its move left it, so an undo can put it back. */
type Moved = Readonly<{ before: ScheduledSend; after: ScheduledSend }>;

// Each batch carries what its toast needs, so one started later never takes
// another's outcome from it.
type Batch = Readonly<
  { moves: readonly Move[]; fallbackZone: string } & (
    | { kind: "move"; sends: readonly ScheduledSend[] }
    | { kind: "undo"; moved: readonly Moved[] }
  )
>;

const BULK_MOVE = ["scheduled-sends", "bulk-move"] as const;

const countOf = (outcomes: readonly MoveOutcome[], kind: MoveOutcome["kind"]) =>
  outcomes.filter((outcome) => outcome.kind === kind).length;

/** The way back: the old moment, against the version the move wrote. */
function moveBack({ before, after }: Moved): Move {
  return {
    id: before.id,
    version: after.version,
    at: before.scheduled_at,
    tz: before.scheduled_tz,
    intent: before.scheduled_intent,
  };
}

/**
 * Several messages to one moment, said in one toast with one Undo. `onMoved`
 * hears the messages that moved; the others stay for another try.
 */
export function useBulkMove(
  readerZone: string,
  onMoved: (moved: readonly ScheduledSend[]) => void,
) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const toast = useToast();
  const queryClient = useQueryClient();
  const counted = (n: number) => ({ count: formatNumber(n, locale) });
  const joined = (parts: readonly (string | null)[]) =>
    parts.filter((part) => part !== null).join(" · ");

  const unconfirmedPart = (n: number) =>
    n > 0 ? plural("sched.bulkNotConfirmed", n, counted(n)) : null;

  const saidBack = (
    moved: readonly Moved[],
    outcomes: readonly MoveOutcome[],
  ) => {
    const returned = countOf(outcomes, "moved");
    const unconfirmed = countOf(outcomes, "unconfirmed");
    const stuck = moved.length - returned - unconfirmed;
    toast.show(
      joined([
        returned > 0
          ? plural("sched.bulkMovedBack", returned, counted(returned))
          : null,
        stuck > 0
          ? plural("sched.bulkNotMovedBack", stuck, counted(stuck))
          : null,
        unconfirmedPart(unconfirmed),
      ]),
      { tone: returned > 0 ? "success" : "warning" },
    );
  };

  const saidMoved = (
    sends: readonly ScheduledSend[],
    outcomes: readonly MoveOutcome[],
  ) => {
    const moved: Moved[] = [];
    outcomes.forEach((outcome, index) => {
      const before = sends[index];
      if (outcome.kind === "moved" && before) {
        moved.push({ before, after: outcome.send });
      }
    });
    const unconfirmed = countOf(outcomes, "unconfirmed");
    const stuck = sends.length - moved.length - unconfirmed;
    onMoved(moved.map(({ before }) => before));
    const [first] = moved;
    toast.show(
      joined([
        first
          ? plural("sched.bulkMoved", moved.length, {
              ...counted(moved.length),
              when: readerMoment(first.after, readerZone, locale, t),
            })
          : null,
        stuck > 0 ? plural("sched.bulkNotMoved", stuck, counted(stuck)) : null,
        unconfirmedPart(unconfirmed),
      ]),
      {
        tone: first ? "success" : "warning",
        action: moved.some(({ before }) => undoable(before))
          ? undoAction(t("sched.undo"), () => undo(moved))
          : undefined,
      },
    );
  };

  const batch = useMutation({
    mutationKey: BULK_MOVE,
    mutationFn: ({ moves, fallbackZone }: Batch) =>
      settleMoves(moves, fallbackZone, queryClient, t),
    onSuccess: (outcomes, done) => {
      if (done.kind === "move") saidMoved(done.sends, outcomes);
      else saidBack(done.moved, outcomes);
    },
  });
  const pending = useIsMutating({ mutationKey: BULK_MOVE }) > 0;

  const undo = (moved: readonly Moved[]) => {
    const now = Date.now();
    const back = moved.filter(({ before }) => undoable(before, now));
    if (back.length === 0) {
      saidBack(moved, []);
      return;
    }
    batch.mutate({
      kind: "undo",
      moved,
      moves: back.map(moveBack),
      fallbackZone: readerZone,
    });
  };

  const move = (sends: readonly ScheduledSend[], chosen: ScheduleFields) => {
    const at = chosen.scheduled_at;
    if (at === undefined) return;
    batch.mutate({
      kind: "move",
      sends,
      moves: sends.map((send) => ({
        id: send.id,
        version: send.version,
        at,
        tz: chosen.scheduled_tz,
        intent: chosen.scheduled_intent,
      })),
      fallbackZone: readerZone,
    });
  };

  return { move, pending };
}
