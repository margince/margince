// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Putting a waiting message down.
//
// The queue's claim is that it is finite: work it and it empties. A message the
// rep has already judged — the newsletter that is not a customer, the reply
// that belongs to a colleague, the one they will get to on Thursday — had no
// way to leave, so it came back every morning and the count above it stayed
// wrong.
//
// Every verb here is undoable from the confirmation it raises, because each one
// REMOVES something from the reader's view. A control whose effect is a
// disappearance needs its way back offered at the moment of the disappearance.
// Finding it again afterwards means knowing which judgement you made.

import { createContext, useContext, useState } from "react";
import { Button } from "../../design-system/atoms";
import { SwipeRow } from "../../design-system/swiperow";
import { formatNumber } from "../../format/format";
import { translatePlural, type useT } from "../../i18n";

import { useFoldedViewport } from "../../lib/viewport";
import {
  SNOOZE_DAYS,
  SNOOZE_EVENTS,
  SNOOZE_SPANS,
  type SnoozeEvent,
  type SnoozeSpan,
  SWIPE_SIDES,
  usePutDown,
} from "../../lib/worklistputdown";
import type { WorklistDisposition, WorklistItem } from "./worklist.queries";
import { DispositionButton, verbCopy, writeState } from "./worklist.verbbutton";

export {
  SNOOZE_DAYS,
  SNOOZE_EVENTS,
  SNOOZE_SPANS,
  type SnoozeEvent,
  type SnoozeSpan,
  SWIPE_SIDES,
  usePutDown,
};

// The whole row, answerable with the thumb where there is no width for verbs.
//
// It wraps the ROW rather than the verbs, and that is the difference between a
// feature and a demo: the row's verbs are ONE item of its layout, so a gesture
// mounted around them would ask a reader to swipe an 83px chip and would draw
// an empty box on a row whose only judgements are the ones the chip does not
// carry. What this box costs the row's layout is stated in worklist.row.css.
//
// Above the fold it draws the row and nothing else. The row's own verbs carry
// the judgements there, and this adds nothing they do not already offer.
export function PutDownByThumb({
  item,
  children,
}: Readonly<{ item: WorklistItem; children: React.ReactNode }>) {
  const folded = useFoldedViewport();
  // ONE MUTATION PER ROW, held here because this is the component both
  // placements sit inside. Two `usePutDown` calls on one row are two mutations
  // with two `pending` flags, and neither disables the other: a menu press
  // followed by a swipe confirm wrote the same judgement twice and raised two
  // toasts, each offering an Undo for a state the other had already cleared.
  // Measured before this was lifted — two PUTs from one row.
  // PER SIDE, because the walk is a position in one direction's list. A single
  // counter shared by both would be moved by a flick the other way, so a reader
  // alternating directions would never step through either side's judgements.
  const [walked, setWalked] = useState({ start: 0, end: 0 });
  const write = useRowPutDown(item);
  const { offered, put, t } = write;
  if (!folded || offered.length === 0) {
    return <PutDown value={write}>{children}</PutDown>;
  }
  return (
    <SwipeRow
      cancelLabel={t("worklist.disposition.swipeCancel")}
      // Advanced on the STAGE rather than the confirm. The walk is how a second
      // flick reaches the second judgement a direction carries, and a counter
      // that moved only when the reader committed would never move for one who
      // dismisses — leaving that judgement unreachable on a phone.
      onStage={(side) =>
        setWalked((seen) => ({ ...seen, [side]: seen[side] + 1 }))
      }
      {...swipeActions(offered, t, put, walked, item.source)}
    >
      <PutDown value={write}>{children}</PutDown>
    </SwipeRow>
  );
}

// The row's one write, handed to whichever control the width leaves standing.
//
// A context rather than a prop, because the verbs are drawn deep inside the
// row's own tree — the caller composes them beside the title and the rank, and
// threading the write through every one of those would make the row's shape
// the write's business.
type T = ReturnType<typeof useT>;

const PutDownContext = createContext<PutDown | null>(null);

function PutDown({
  value,
  children,
}: Readonly<{ value: PutDown; children: React.ReactNode }>) {
  return (
    <PutDownContext.Provider value={value}>{children}</PutDownContext.Provider>
  );
}

export type PutDown = ReturnType<typeof usePutDown>;

// The row's one write, the one PutDownByThumb or OneRowWrite holds, so a press
// in the menu and a swipe confirm cannot write twice. Verbs drawn outside a row
// get their own. Both hooks run either way: a hook cannot be called conditionally.
export function useRowPutDown(item: WorklistItem): PutDown {
  const shared = useContext(PutDownContext);
  const own = usePutDown(item);
  return shared?.rowId === item.id ? shared : own;
}

// One write for a card that draws its own controls around a row, such as a tick.
export function OneRowWrite({
  item,
  children,
}: Readonly<{ item: WorklistItem; children: React.ReactNode }>) {
  return <PutDown value={usePutDown(item)}>{children}</PutDown>;
}

// Done, beside the row's answer: the one judgement that finishes the row. Below
// the fold it is a line of the row's menu instead, for the width arithmetic in
// design-system/swiperow.tsx's header. A card that wraps its verbs keeps it.
export function DoneVerb({
  write,
  kept = false,
}: Readonly<{ write: PutDown; kept?: boolean }>) {
  const folded = useFoldedViewport() && !kept;
  const { offered, put, writing, t, source } = write;
  if (folded || !offered.includes("handled")) {
    return null;
  }
  return (
    <DispositionButton
      disposition="handled"
      source={source}
      writing={writing}
      onPress={() => put("handled")}
      t={t}
    />
  );
}

// The judgements that put the row down for now, first in the row's menu: Done
// below the fold, then the snooze and its longer answers. A swipe carries the
// same judgements for a thumb. These lines are the route a keyboard, a switch
// or a screen reader takes, and they mount on the menu's first open.
export function PutDownLines({
  write,
  kept = false,
}: Readonly<{ write: PutDown; kept?: boolean }>) {
  const folded = useFoldedViewport() && !kept;
  const { offered, put, writing, t, locale, source } = write;
  const line = (disposition: WorklistDisposition) => (
    <DispositionButton
      disposition={disposition}
      source={source}
      writing={writing}
      onPress={() => put(disposition)}
      t={t}
    />
  );
  const snoozes = offered.includes("snooze");
  return (
    <>
      {folded && offered.includes("handled") && line("handled")}
      {snoozes && line("snooze")}
      {/* The LONGER SPANS, as lines of their own rather than behind a second
          control: a popover inside a menu is a second layer over a surface
          already floating. The plain Snooze above still sends the default
          day. Each line carries its own sentence, "Snooze for 3 days", because
          a bare "3 days" is a fragment whose subject a reader has to guess. */}
      {snoozes &&
        SNOOZE_SPANS.filter((days) => days !== SNOOZE_DAYS).map((days) => (
          <Button
            key={days}
            action="snooze"
            variant="ghost"
            {...writeState(writing, { disposition: "snooze", until: days })}
            onClick={() => put("snooze", days)}
          >
            {translatePlural(
              locale,
              "worklist.disposition.snoozeForDays",
              days,
              { value: formatNumber(days, locale) },
            )}
          </Button>
        ))}
      {/* The event answers after the spans: a rep reaching for a snooze most
          often still means a duration, and these add the case a duration
          cannot state. */}
      {snoozes &&
        SNOOZE_EVENTS.map((event) => (
          <Button
            key={event}
            action="snooze"
            variant="ghost"
            {...writeState(writing, { disposition: "snooze", until: event })}
            onClick={() => put("snooze", event)}
          >
            {t(`worklist.disposition.snoozeUntil.${event}` as const)}
          </Button>
        ))}
    </>
  );
}

// The judgements that say the row is not the reader's work. They come last in
// the menu, since they take the row off the list.
export function HandBackLines({ write }: Readonly<{ write: PutDown }>) {
  const { offered, put, writing, t, source } = write;
  return (
    <>
      {offered
        .filter(
          (disposition) =>
            disposition !== "handled" && disposition !== "snooze",
        )
        .map((disposition) => (
          <DispositionButton
            key={disposition}
            disposition={disposition}
            source={source}
            writing={writing}
            onPress={() => put(disposition)}
            t={t}
          />
        ))}
    </>
  );
}

// The two sides, built from what the SERVER offered rather than from the map.
//
// A judgement the server did not offer draws no gesture, the same rule the
// buttons follow — the client keeping its own idea of which rows a rep may
// judge is how a verb 404s or a rep loses one they were entitled to. Where a
// side has no offered judgement it is simply absent, and SwipeRow stages
// nothing that way.
export function swipeActions(
  offered: readonly WorklistDisposition[],
  t: T,
  put: (disposition: WorklistDisposition) => void,
  walked: Readonly<{ start: number; end: number }>,
  source = "",
) {
  const side = (which: "start" | "end") => {
    const here = offered.filter((one) => SWIPE_SIDES[one] === which);
    // Repeated swipes WALK the side rather than restaging the same judgement,
    // so a direction carrying two of them reaches both. Modulo rather than a
    // stop at the end: a reader who has swiped past what they wanted gets it
    // again on the next flick instead of a direction that stops answering.
    const one = here[walked[which] % here.length];
    if (one === undefined) {
      return undefined;
    }
    return {
      label: t(verbCopy(one, source).label),
      onAct: () => put(one),
    };
  };
  return { start: side("start"), end: side("end") };
}
