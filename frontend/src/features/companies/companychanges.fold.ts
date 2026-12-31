// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";

export type Signal = components["schemas"]["Signal"];

/** One change as the list shows it. */
export type Change = Readonly<{
  /** The reading the row words. */
  signal: Signal;
  /** That reading and the older ones it overrules, which leave with it. */
  signals: readonly Signal[];
}>;

/** The website's technology changes as one row, newest first. */
export type TechnologyChanges = Readonly<{
  technology: readonly [Change, ...Change[]];
}>;

export type ChangeRow = Change | TechnologyChanges;

/** What a technology row says it counts. */
export type TechnologyCount = Readonly<{
  count: number;
  /** The names of those the server sent in parts. */
  names: readonly string[];
}>;

export type TechnologyTally = Readonly<
  Record<"gone" | "new" | "changed", TechnologyCount>
>;

const SEVERITY_RANK: ReadonlyMap<string, number> = new Map([
  ["urgent", 0],
  ["warn", 1],
]);

const rankOf = ({ signal }: Change) =>
  SEVERITY_RANK.get(signal.severity) ?? SEVERITY_RANK.size;

const newestFirst = (a: Signal, b: Signal) =>
  Date.parse(b.detected_at) - Date.parse(a.detected_at);

/** The rows of the list: the most serious first, the technology row last. */
export function changeRows(signals: readonly Signal[]): ChangeRow[] {
  const changes = latestReadings(signals);
  const [newest, ...older] = changes.filter(
    ({ signal }) => signal.kind === "technical_change",
  );
  if (!newest || older.length === 0) return bySeverity(changes);
  const others = changes.filter(
    ({ signal }) => signal.kind !== "technical_change",
  );
  return [...bySeverity(others), { technology: [newest, ...older] }];
}

// The sort is stable, so each severity keeps its newest first.
const bySeverity = (changes: readonly Change[]) =>
  [...changes].sort((a, b) => rankOf(a) - rankOf(b));

function latestReadings(signals: readonly Signal[]): Change[] {
  const readings = new Map<string, [Signal, ...Signal[]]>();
  for (const signal of [...signals].sort(newestFirst)) {
    const subject = subjectOf(signal);
    const read = readings.get(subject);
    if (read) read.push(signal);
    else readings.set(subject, [signal]);
  }
  return [...readings.values()].map((read) => ({
    signal: read[0],
    signals: read,
  }));
}

/** What a signal is about, so that "gone" and "new" for one product meet. */
function subjectOf({ id, technical_change: parts }: Signal): string {
  return parts ? JSON.stringify([parts.field, parts.value]) : id;
}

const TALLY_OF: ReadonlyMap<string, keyof TechnologyTally> = new Map([
  ["appeared", "new"],
  ["gone", "gone"],
]);

/** A change without parts counts as changed, and has no name to give. */
export function tallyTechnology(changes: readonly Change[]): TechnologyTally {
  const under = (group: keyof TechnologyTally): TechnologyCount => {
    const parts = changes
      .map(({ signal }) => signal.technical_change)
      .filter(
        (part) => (TALLY_OF.get(part?.direction ?? "") ?? "changed") === group,
      );
    return {
      count: parts.length,
      names: parts.flatMap((part) => (part ? [part.value] : [])),
    };
  };
  return { gone: under("gone"), new: under("new"), changed: under("changed") };
}
