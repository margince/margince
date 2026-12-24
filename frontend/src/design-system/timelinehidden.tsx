// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// How a timeline draws mail hidden as not relevant: its badge, and the verbs
// that stay in view because Restore is all such a row offers.

import { HiddenMailBadge } from "./hiddenmailbadge";
import { MoveFlag, type TimelineEntry } from "./timelineentry";

/** Whether every loaded message of a group is hidden, so the group says it once. */
export function allHidden(entries: readonly TimelineEntry[]): boolean {
  return entries.every((entry) => entry.mailHidden);
}

/** Whose move a thread waits on, or that it is hidden. */
export function ThreadMove({
  entries,
}: Readonly<{ entries: readonly TimelineEntry[] }>) {
  const [newest] = entries;
  if (allHidden(entries)) {
    return <HiddenMailBadge />;
  }
  return newest && !newest.mailHidden ? <MoveFlag entry={newest} /> : null;
}

/** A row's verbs, shown on hover; a hidden email's Restore is always in view. */
export function RowVerbs({ entry }: Readonly<{ entry: TimelineEntry }>) {
  return entry.actions ? (
    <span className={verbsClass(entry.mailHidden)}>{entry.actions}</span>
  ) : null;
}

/** The newest message's verbs, and Restore when only earlier ones are hidden. */
export function ThreadVerbs({
  entries,
}: Readonly<{ entries: readonly TimelineEntry[] }>) {
  const [newest] = entries;
  const hidden = entries.find((entry) => entry.mailHidden);
  const restore = newest?.mailHidden ? undefined : hidden?.actions;
  return newest?.actions || restore ? (
    <span className={verbsClass(hidden !== undefined)}>
      {restore}
      {newest?.actions}
    </span>
  ) : null;
}

/**
 * A folded run's verbs: the newest copy's. Hidden members are different
 * threads, so a run of them offers none and each opened member has its own.
 */
export function RunVerbs({
  entries,
  open,
}: Readonly<{ entries: readonly TimelineEntry[]; open: boolean }>) {
  const [newest] = entries;
  if (!newest || (newest.mailHidden && (open || entries.length > 1))) {
    return null;
  }
  return <RowVerbs entry={newest} />;
}

function verbsClass(inView = false): string {
  return inView ? "tl-actions tl-actions-inview" : "tl-actions";
}
