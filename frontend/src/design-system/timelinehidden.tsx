// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// How a timeline draws mail hidden as not relevant: its badge, its verbs, and
// the runs of it the reader opened.

import { useState } from "react";
import { HiddenMailBadge } from "./hiddenmailbadge";
import {
  MoveFlag,
  type TimelineEntry,
  type TimelineGroup,
} from "./timelineentry";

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
