// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// One JSON value kept in browser storage for the signed-in seat. A value kept
// for another seat reads as none, so a session that lapsed hands nothing to the
// next one. The caller decides the shape of the value and what is kept of it.

import { useSyncExternalStore } from "react";
import { useViewerId } from "./session";
import {
  readStored,
  readStoredJson,
  removeStored,
  type StorageKey,
  watchStored,
  writeStored,
} from "./storage";

/** The store of one key. `parse` shapes the stored object, which names its seat. */
export function seatStore<T extends { seat: string }>(
  key: StorageKey,
  parse: (value: unknown) => T | null,
) {
  const watch = (changed: () => void) => watchStored(key, changed);
  const snapshot = () => readStored(key);
  const read = (seat: string | undefined): T | null => {
    const kept = readStoredJson(key, parse);
    return kept && seat !== undefined && kept.seat === seat ? kept : null;
  };
  return {
    read,
    /** Keeps the fields of `value`, as `parse` reads them, for `seat`, or forgets it for null. With no seat known nothing is written. */
    write(seat: string | undefined, value: object | null): void {
      if (seat === undefined) return;
      if (value === null) removeStored(key);
      else writeStored(key, JSON.stringify({ seat, ...value }));
    },
    /** The seat's value, read again whenever the stored text changes. */
    useValue(): T | null {
      const seat = useViewerId();
      // The stored text is the snapshot, so a render reads one parse per write.
      const raw = useSyncExternalStore(watch, snapshot, snapshot);
      return raw === null ? null : read(seat);
    },
  };
}
