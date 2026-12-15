// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useCallback, useSyncExternalStore } from "react";
import { flushSync } from "react-dom";
import { useViewerId } from "../../lib/session";
import {
  readStored,
  removeStored,
  STORAGE_KEYS,
  watchStored,
  writeStored,
} from "../../lib/storage";

const COMPACT = "compact";

const keyFor = (user: string) => ({
  family: STORAGE_KEYS.homeMastheadCompact,
  member: user,
});

const unwatched = () => {};

/** Whether this reader prints the Daily and the Weekly compact, and the setter.
 *  The full masthead is the default, so only the compact choice is kept. */
export function useCompactMasthead(): readonly [
  boolean,
  (compact: boolean) => void,
] {
  const user = useViewerId();
  const subscribe = useCallback(
    (changed: () => void) =>
      user === undefined ? unwatched : watchStored(keyFor(user), changed),
    [user],
  );
  const read = () => (user === undefined ? null : readStored(keyFor(user)));
  const compact = useSyncExternalStore(subscribe, read, read) === COMPACT;
  const choose = useCallback(
    (next: boolean) => {
      if (user === undefined) return;
      if (next) writeStored(keyFor(user), COMPACT);
      else removeStored(keyFor(user));
    },
    [user],
  );
  return [compact, choose];
}

/** Folds or opens the masthead in one eased step (masthead.css); under reduced
 *  motion, or in a browser without view transitions, it changes at once. */
export function turnMasthead(change: () => void): void {
  const still = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  if (still || !("startViewTransition" in document)) {
    change();
    return;
  }
  const root = document.documentElement;
  root.dataset.mastheadTurn = "";
  const settle = () => {
    delete root.dataset.mastheadTurn;
  };
  const turn = document.startViewTransition(() => flushSync(change));
  void turn.finished.then(settle, settle);
}
