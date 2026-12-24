// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What a timeline adds for mail hidden as not relevant: verbs that stay in
// view, and the runs of it the reader opened.

import { useState } from "react";
import type { TimelineEntry, TimelineGroup } from "./timelineentry";

/** The messages and threads a folding row stands for, so focus can find one. */
export function holdsOf(group: TimelineGroup): string {
  return group.entries
    .flatMap(({ id, threadKey }) => (threadKey ? [id, threadKey] : [id]))
    .join(" ");
}

/** A row's verbs, shown on hover; a hidden email's Restore is always in view. */
export function RowVerbs({ entry }: Readonly<{ entry: TimelineEntry }>) {
  return entry.actions ? (
    <span className={verbsClass(entry.mailHidden)}>{entry.actions}</span>
  ) : null;
}

/**
 * A folded run's verbs: the newest copy's. A hidden run may hold several
 * threads, and Restore brings back one, so each opened member has its own.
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

/**
 * Which runs of hidden mail the reader opened, by the messages in them. A run
 * is keyed by its newest message, so restoring that one remounts the rest.
 */
export function useOpenedRuns(groups: readonly TimelineGroup[]) {
  const [opened, setOpened] = useState<ReadonlySet<string>>(new Set());
  const wasOpened = (group: TimelineGroup) =>
    group.entries.some((entry) => entry.mailHidden && opened.has(entry.id));
  // A page loaded later adds messages to an opened run.
  const joined = groups
    .filter(wasOpened)
    .flatMap((group) => group.entries.map((entry) => entry.id))
    .filter((id) => !opened.has(id));
  if (joined.length > 0) {
    setOpened(new Set([...opened, ...joined]));
  }
  const mark = (group: TimelineGroup, open: boolean) => {
    const ids = new Set(group.entries.map((entry) => entry.id));
    const others = [...opened].filter((id) => !ids.has(id));
    setOpened(new Set(open ? [...others, ...ids] : others));
  };
  return { wasOpened, mark };
}

function verbsClass(inView = false): string {
  return inView ? "tl-actions tl-actions-inview" : "tl-actions";
}
