// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { type WrittenByWriter, writtenByRule } from "../lib/writtenby";
import type { PeekContent } from "./peek";
import type { ReadingTone } from "./readingtone";

/**
 * What may take the next-step slot, most pressing first. A move the record's
 * own rules already weighed as due outranks what just came in. What just came
 * in outranks a draft waiting for approval, an overdue invoice and a task. So
 * the reader never meets "nothing to do" under a mail that asks.
 */
export const FOCUS_STEP_KINDS = [
  "urgent",
  "inbound",
  "draft",
  "invoice",
  "task",
] as const;

export type FocusStepKind = (typeof FOCUS_STEP_KINDS)[number];

/** The most signals a card shows: past four, the row stops being read. */
export const FOCUS_SIGNAL_LIMIT = 4;

/** Who wrote a line of the card. `typed` is a colleague's or a customer's own
 *  words. `undefined` is a writer the server left unnamed. */
export type FocusWriter = WrittenByWriter | "typed" | undefined;

/** Whether the line stands in Margince's bubble: violet always means AI, so
 *  only a model's words do, and a line with no named writer keeps its mark. */
export function modelWords(writtenBy: FocusWriter): boolean {
  return writtenBy !== "typed" && !writtenByRule(writtenBy);
}

/** The status line: one word in its tone, and the one fact behind it. */
export type FocusStatus = Readonly<{
  word: string;
  tone: ReadingTone;
  driver?: ReactNode;
  // Who wrote the driver.
  writtenBy: FocusWriter;
  // Another line on the card gives the driver too, so it needs no place of its
  // own once a step's fact takes the status line.
  repeated?: boolean;
  // "Updated 3 days ago", given only when the reading is old enough to doubt.
  updated?: string;
}>;

export type FocusSnooze = Readonly<{
  onSnooze: () => void;
  pending?: boolean;
  // Names what the deferral does where it is no snooze to a date.
  label?: string;
  // Who it hides the move from, said on hover and focus.
  hint?: string;
}>;

/** What a step Margince raised is: a situation it states, or an act it
 *  suggests. */
export type FocusSays = "fact" | "suggestion";

/** One candidate for the next-step slot, with the verbs that settle it. */
export type FocusStep = Readonly<{
  key: string;
  kind: FocusStepKind;
  title: ReactNode;
  // Who wrote the title and `why`.
  writtenBy: FocusWriter;
  // How late, or what makes it due ("19 days late", "New email"). `on` is the
  // day a bare "Overdue" fell due, which the badge reads as the timeline does.
  late?: Readonly<{ label: string; tone: ReadingTone; on?: string }>;
  // The task's own words, one line cut at the edge.
  detail?: string;
  // What the reader needs before they act: who holds it, when it is due.
  sub?: ReactNode;
  // Why Margince raises it. It waits in the Breakdown, or stands under the
  // step on a card with none.
  why?: ReactNode;
  // A fact takes the status line. A suggestion is the step's own line and says
  // that it is one. Absent, the step is open work and its title stands alone.
  says?: FocusSays;
  // The verb carries the title's words, so the line is drawn only for a
  // reader who gets no verb.
  titleInVerb?: boolean;
  // A link to what the step was read from.
  insight?: ReactNode;
  // The rows that link names; the card drops it when its evidence quotes them.
  insightIds?: readonly string[];
  // Verbs that write nothing, only open a place; a `statement` keeps them.
  open?: ReactNode;
  action?: ReactNode;
  snooze?: FocusSnooze;
}>;

/** What the step or the status rests on, in the record's own words. */
export type FocusEvidence = Readonly<{
  // What said it, and when ("Email · 16 Nov").
  head?: ReactNode;
  // Its words, held to two lines.
  quote?: string;
  // Margince filed the row, so the byline names it.
  byMargince?: boolean;
  // Who wrote its words, where the row says so; a model's badge is violet.
  writtenBy?: WrittenByWriter;
  // The row it quotes, so a receipt naming only that row is not said twice.
  activityId?: string;
  onOpen?: () => void;
  openLabel?: string;
}>;

/** One fact with its age, such as "Next meeting · None booked". */
export type FocusSignal = Readonly<{
  key: string;
  label: string;
  value: string;
  detail?: string;
  // The value says nothing is there ("None booked"): the figures' face in a
  // quieter ink, unless the tile carries the state.
  absent?: boolean;
  tone?: ReadingTone;
  // The tab its rows are on, or the one record it names, as the tile's door.
  onOpen?: () => void;
  href?: string;
}>;

/** Gives each signal named in `doors` its way to where its rows are. */
export const withDoors = (
  signals: readonly FocusSignal[],
  doors: Readonly<Record<string, Pick<FocusSignal, "onOpen" | "href">>>,
): FocusSignal[] => signals.map((each) => ({ ...each, ...doors[each.key] }));

/** The other open tasks behind the step: how many, where the list is, and
 *  which they are. */
export type FocusMore = Readonly<{
  count: number;
  onOpen: () => void;
  peek?: PeekContent;
}>;

/** Ranks the candidates for the next-step slot, keeping a caller's order
 *  between two of one kind. */
export function rankFocusSteps(steps: readonly FocusStep[]): FocusStep[] {
  return steps
    .map((step, index) => ({ step, index }))
    .sort(
      (a, b) =>
        FOCUS_STEP_KINDS.indexOf(a.step.kind) -
          FOCUS_STEP_KINDS.indexOf(b.step.kind) || a.index - b.index,
    )
    .map(({ step }) => step);
}

// The evidence line already quotes every row `ids` names, so a receipt or a
// step's link to them would say one fact twice.
export function quotedAlready(
  evidence: FocusEvidence | undefined,
  ids: readonly string[] | undefined,
): boolean {
  const quoted = evidence?.activityId;
  return (
    quoted !== undefined &&
    ids !== undefined &&
    ids.length > 0 &&
    ids.every((id) => id === quoted)
  );
}
