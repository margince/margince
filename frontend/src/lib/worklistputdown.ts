// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The write that puts one Worklist row down (Done, Snooze, Not mine, Not sales),
// with its receipt and its Undo. The Worklist and Home both place it. Each
// draws its own controls and hands them this one write, so a row put down in
// either leaves the other too.

import { useRef, useState } from "react";
import type { components } from "../api/schema";
import { undoAction, useToast } from "../design-system/toast";
import { formatNumber } from "../format/format";
import { type Locale, translatePlural, useLocale, useT } from "../i18n";
import { useSeatUndo } from "./seatundo";
import { calendarSnooze } from "./snoozetime";
import { useViewerZone } from "./viewerzone";
import { doneFailure, useMarkRowsDone } from "./worklistdone";
import { useClearDisposition, useSetDisposition } from "./worklistwrites";

type WorklistItem = components["schemas"]["WorklistItem"];
type ReopenCondition = components["schemas"]["ReopenCondition"];
type WorklistDisposition = NonNullable<WorklistItem["dispositions"]>[number];

// Which answer a press sent, as opposed to the fact that one is out.
//
// The judgements on a row are alternatives, so the band tells the control that
// started a write from the ones standing down. The disposition alone cannot do
// that, because three snooze answers send it with different moments behind it.
export type PutDownAnswer = Readonly<{
  disposition: WorklistDisposition;
  until?: SnoozeSpan | SnoozeEvent;
}>;

// Typed as a full `Record`. A fourth disposition added to the contract fails
// the build here instead of shipping a verb no phone can reach.
export const SWIPE_SIDES = {
  handled: "end",
  snooze: "end",
  not_mine: "start",
  not_sales: "start",
} as const satisfies Record<WorklistDisposition, "start" | "end">;

// The dispositions this build can draw. A newer server may send a verb this
// tab has no label or swipe side for, and drawing it would show a raw key.
export function knownDispositions(
  sent: readonly string[] | undefined,
): WorklistDisposition[] {
  return (sent ?? []).filter((one): one is WorklistDisposition =>
    Object.hasOwn(SWIPE_SIDES, one),
  );
}

// How long a snooze lasts when the reader does not say.
//
// One working day. The verb answers "not now, but today is not over", so a rep
// pressing it at ten in the morning means tomorrow morning. The plain press
// takes this default, so the fast path is one click.
export const SNOOZE_DAYS = 1;

// The spans a reader can choose instead.
//
// The server takes any future instant. `snoozed_until` is caller-supplied and
// validated only as "later than now", so tomorrow was this file's limit and not
// the product's. A rep who knows a customer is away all week had to press the
// same button seven mornings running.
//
// Days, not named moments ("this evening", "Monday"). A named moment is a claim
// about the reader's calendar: "Monday" is three days from a Friday and seven
// from a Monday. A queue that guessed wrong would hide work for days nobody
// asked for. A span says what it does.
export const SNOOZE_SPANS = [1, 3, 7] as const;

export type SnoozeSpan = (typeof SNOOZE_SPANS)[number];

// The two answers a span cannot give.
//
// Every span above is a guess about when the world will move. A guess is
// usually wrong in one direction. Too short and the row is back while the
// customer is still silent. Too long and the customer waited. These say what
// the rep is waiting for, and the server decides when it happened.
//
// `meeting` is not here. It needs the rep to name which meeting, which is a
// picker over the record's calendar and not a line in this list. Offering it
// without one would send a condition the server refuses. The server takes it
// today and this surface does not yet ask for it.
export const SNOOZE_EVENTS = ["reply"] as const satisfies readonly Exclude<
  ReopenCondition,
  "time" | "meeting"
>[];

export type SnoozeEvent = (typeof SNOOZE_EVENTS)[number];

// Which undo reach each judgement takes back.
//
// `not_sales` bound the whole workspace. Its undo has to say `thread`, or it
// would clear a reader-state row that was never written and leave the thread
// hidden from everybody. The two personal states clear the reader's own.
function undoScope(disposition: WorklistDisposition): "mine" | "thread" {
  return disposition === "not_sales" ? "thread" : "mine";
}

// A judgement for the whole workspace is anybody's to take back, so there the
// server's permission check decides alone.
function undoVerb(
  scope: "mine" | "thread",
  seatUndo: ReturnType<typeof useSeatUndo>,
) {
  return scope === "mine" ? seatUndo : undoAction;
}

type T = ReturnType<typeof useT>;

// Putting one row down, as an action the caller places.
//
// The verbs and the swipe are two placements of one capability, so the write
// lives here and neither owns the other. The row draws buttons where there is
// width and hands the same `put` to the gesture where there is not. With two
// copies of this mutation, one placement keeps working after the other stops.
export function usePutDown(item: WorklistItem) {
  const readerZone = useViewerZone();
  const t = useT();
  const { locale } = useLocale();
  const toast = useToast();
  const seatUndo = useSeatUndo();
  const set = useSetDisposition();
  const clear = useClearDisposition();
  const done = useMarkRowsDone();
  const offered = knownDispositions(item.dispositions);
  // The answer the last press sent. It is read only through `writing` below,
  // so nothing clears it. An answer that is not in flight is not consulted.
  // Every press that puts one in flight records it first.
  const [pressed, setPressed] = useState<PutDownAnswer | undefined>(undefined);
  // Whether a write from this row is out, read synchronously at the press.
  //
  // `set.isPending` answers the same question for the drawing. It cannot guard
  // the press, because a handler belongs to the render that made it. `SwipeRow`
  // keeps the staged action in its own state. A confirm can run a `put` whose
  // closure was built before any write started, so `isPending` is false while
  // a request is in the air. Two contradictory judgements reached the
  // server for one message that way. Two undo toasts followed, each offering to
  // clear what the other had just written.
  const writeIsOut = useRef(false);
  const put = (
    disposition: WorklistDisposition,
    // A span or an event, never both. They are alternative answers to "come
    // back when", and the server refuses a snooze carrying a moment it does
    // not wait for.
    until?: SnoozeSpan | SnoozeEvent,
  ) => {
    // One write per row at a time, held here and not at each control. The verbs
    // refuse their own second press, and a swipe confirm does not go through
    // them.
    if (writeIsOut.current) {
      return;
    }
    const event = typeof until === "string" ? until : undefined;
    const days = typeof until === "number" ? until : undefined;
    writeIsOut.current = true;
    setPressed({ disposition, until });
    // Done goes to the Worklist's own endpoint on every row, so a row that is
    // not a message takes it too. The other judgements are a message's own.
    const handled = disposition === "handled";
    const row = { source: item.source, row_id: item.id };
    // A failed undo needs saying: the toast is gone once Undo is pressed, so
    // silence would leave the row hidden with no way back.
    const undoFailed = {
      onError: () =>
        toast.show(t("worklist.disposition.undoFailed"), { tone: "danger" }),
    };
    const scope = undoScope(disposition);
    const undo = undoVerb(scope, seatUndo);
    const settled = {
      onSuccess: () =>
        toast.show(doneText(disposition, until, item.source, t, locale), {
          action: undo(t("worklist.disposition.undo"), () =>
            handled
              ? done.mutate({ rows: [row], reopen: true }, undoFailed)
              : clear.mutate({ activityId: item.id, scope }, undoFailed),
          ),
        }),
      onError: (error: unknown) => {
        const failure = handled
          ? doneFailure(error)
          : ({ key: "worklist.disposition.failed", tone: "danger" } as const);
        toast.show(t(failure.key), { tone: failure.tone });
      },
      // Settled either way, so a refusal releases the row rather than leaving
      // it unanswerable until the reader reloads.
      onSettled: () => {
        writeIsOut.current = false;
      },
    };
    if (handled) {
      done.mutate({ rows: [row] }, settled);
      return;
    }
    set.mutate(
      {
        activityId: item.id,
        source: item.source,
        disposition,
        ...(disposition === "snooze"
          ? event
            ? { reopenOn: event }
            : {
                reopenOn: "time" as const,
                ...calendarSnooze(Date.now(), days ?? SNOOZE_DAYS, readerZone),
              }
          : {}),
      },
      settled,
    );
  };
  return {
    offered,
    source: item.source,
    rowId: item.id,
    put,
    // The answer whose write is out, or nothing while none is. It is not a bare
    // boolean. Every control in the band reads the same value, and each one
    // needs to know whether the write out is its own.
    writing: set.isPending || done.isPending ? pressed : undefined,
    t,
    locale,
  };
}

// What the confirmation says a press did.
//
// The span has to reach this sentence or the sentence is false. The default
// press does bring the row back tomorrow. Once a reader could choose seven
// days, that line said "back tomorrow" for a row returning next week. A
// confirmation that misstates what just happened is worse than none, because
// the reader believes it and stops checking.
//
// Only the snooze needs the span. The other judgements name no moment, so they
// keep the sentence they had.
function doneText(
  disposition: WorklistDisposition,
  until: SnoozeSpan | SnoozeEvent | undefined,
  source: WorklistItem["source"],
  t: T,
  locale: Locale,
): string {
  // Only a waiting message comes back when they write again. Any other row
  // comes back when something new happens on what it is about.
  if (disposition === "handled" && source === "domain_question") {
    return t("worklist.disposition.done.notNow");
  }
  if (disposition === "handled" && source !== "customer_waiting") {
    return t("worklist.disposition.done.handledRow");
  }
  if (disposition !== "snooze") {
    return t(`worklist.disposition.done.${disposition}` as const);
  }
  if (typeof until === "string") {
    return t(`worklist.disposition.doneSnoozeUntil.${until}` as const);
  }
  const span = until ?? SNOOZE_DAYS;
  return translatePlural(locale, "worklist.disposition.doneSnooze", span, {
    value: formatNumber(span, locale),
  });
}
