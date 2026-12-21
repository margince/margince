// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { undoAction, useToast } from "../../design-system/toast";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { ScheduleFields } from "./composeschedule";
import { messageZone, readerMoment } from "./scheduledmoment";
import type { ScheduledSend } from "./scheduledqueue";
import type { Move } from "./scheduledsends.reschedule";
import { patchMove } from "./scheduledsends.writes";

// No batch endpoint: one write per message, a few at a time, so a long
// selection neither queues behind one request nor floods the server.
const IN_FLIGHT = 4;

type Outcome = Readonly<
  { ok: true; send: ScheduledSend } | { ok: false; error: unknown }
>;

/** Runs `write` over every item, at most `IN_FLIGHT` at once, keeping their order. */
export async function settleEach<Item>(
  items: readonly Item[],
  write: (item: Item) => Promise<ScheduledSend>,
): Promise<Outcome[]> {
  const outcomes: Outcome[] = [];
  const waiting = [...items.entries()];
  const worker = async () => {
    for (let next = waiting.shift(); next; next = waiting.shift()) {
      const [index, item] = next;
      outcomes[index] = await write(item).then(
        (send): Outcome => ({ ok: true, send }),
        (error: unknown): Outcome => ({ ok: false, error }),
      );
    }
  };
  await Promise.all(
    Array.from({ length: Math.min(IN_FLIGHT, items.length) }, worker),
  );
  return outcomes;
}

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

type Batch = Readonly<{ moves: readonly Move[]; fallbackZone: string }>;

/** A message as it was and as its move left it, so an undo can put it back. */
type Moved = Readonly<{ before: ScheduledSend; after: ScheduledSend }>;

/** The way back: the old moment, against the version the move returned. */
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
 * hears the messages that moved; the refused ones stay for another try.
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
  const batch = useMutation({
    mutationFn: ({ moves, fallbackZone }: Batch) =>
      settleEach(moves, (move) => patchMove(move, fallbackZone, t)),
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: ["scheduled-sends"] }),
  });
  const counted = (n: number) => ({ count: formatNumber(n, locale) });

  const undo = (moved: readonly Moved[]) => {
    // A moment already past is refused by the server, so it is not asked.
    const now = Date.now();
    const back = moved.filter(
      ({ before }) => Date.parse(before.scheduled_at) > now,
    );
    const said = (returned: number) => {
      const stuck = moved.length - returned;
      toast.show(
        [
          returned > 0
            ? plural("sched.bulkMovedBack", returned, counted(returned))
            : null,
          stuck > 0
            ? plural("sched.bulkNotMovedBack", stuck, counted(stuck))
            : null,
        ]
          .filter((part) => part !== null)
          .join(" · "),
        { tone: returned > 0 ? "success" : "warning" },
      );
    };
    if (back.length === 0) {
      said(0);
      return;
    }
    batch.mutate(
      { moves: back.map(moveBack), fallbackZone: readerZone },
      {
        onSuccess: (outcomes) =>
          said(outcomes.filter((outcome) => outcome.ok).length),
      },
    );
  };

  const move = (sends: readonly ScheduledSend[], chosen: ScheduleFields) => {
    const at = chosen.scheduled_at;
    if (at === undefined) return;
    const moves = sends.map((send) => ({
      id: send.id,
      version: send.version,
      at,
      tz: chosen.scheduled_tz,
      intent: chosen.scheduled_intent,
    }));
    batch.mutate(
      { moves, fallbackZone: readerZone },
      {
        onSuccess: (outcomes) => {
          const moved: Moved[] = [];
          outcomes.forEach((outcome, index) => {
            const before = sends[index];
            if (outcome.ok && before)
              moved.push({ before, after: outcome.send });
          });
          const refused = sends.length - moved.length;
          onMoved(moved.map(({ before }) => before));
          const [first] = moved;
          toast.show(
            [
              first
                ? plural("sched.bulkMoved", moved.length, {
                    ...counted(moved.length),
                    when: readerMoment(first.after, readerZone, locale, t),
                  })
                : null,
              refused > 0
                ? plural("sched.bulkNotMoved", refused, counted(refused))
                : null,
            ]
              .filter((part) => part !== null)
              .join(" · "),
            {
              tone: first ? "success" : "warning",
              action: first
                ? undoAction(t("sched.undo"), () => undo(moved))
                : undefined,
            },
          );
        },
      },
    );
  };

  return { move, pending: batch.isPending };
}
