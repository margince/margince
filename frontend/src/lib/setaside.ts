// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { useT } from "../i18n";
import { useUndoableRemoval } from "./undoableremoval";

/**
 * The "Not now" every record page's move carries, and the Undo after it.
 *
 * The row leaves once the server's re-read says so. Each page hands in its own
 * two calls and the read to refresh. `idOf` names an item, and each item waits
 * and fails on its own, whatever is pressed after it.
 */
export function useSetAside<Item>({
  setAside,
  restore,
  refresh,
  idOf,
  removed: removedWords,
  restored: restoredWords,
}: Readonly<{
  setAside: (item: Item) => Promise<void>;
  restore: (item: Item) => Promise<void>;
  refresh: () => Promise<unknown>;
  idOf: (item: Item) => string;
  // The toast for a verb that says more than "set aside".
  removed?: string;
  // The toast after Undo, where "Back on the card" is not where it went.
  restored?: string;
}>) {
  const t = useT();
  const toasts = useUndoableRemoval<Item>({
    removed: removedWords ?? t("record.setAside.done"),
    restored: restoredWords ?? t("record.setAside.restored"),
  });
  // The callbacks live on the hooks rather than on `mutate`. The Undo runs
  // after the row has left, and React Query drops a call's own callbacks once
  // its component is gone.
  const back = useMutation({
    mutationFn: async (item: Item) => {
      await restore(item);
      await refresh();
    },
    onSuccess: toasts.restored.onSuccess,
    onError: toasts.restored.onError,
  });
  const removed = toasts.removed((item) => back.mutate(item));
  // Each item's last press, until it lands.
  const [presses, setPresses] = useState<ReadonlyMap<string, "saving" | Error>>(
    new Map(),
  );
  const note = (item: Item, state?: "saving" | Error) =>
    setPresses((held) => {
      const next = new Map(held);
      if (state) next.set(idOf(item), state);
      else next.delete(idOf(item));
      return next;
    });
  const away = useMutation({
    mutationFn: async (item: Item) => {
      await setAside(item);
      await refresh();
    },
    onSuccess: (_data, item) => {
      note(item);
      removed.onSuccess(item);
    },
    onError: (error, item) => note(item, error),
  });
  return {
    deferOf: (item: Item) => {
      const press = presses.get(idOf(item));
      return {
        onDefer: () => {
          note(item, "saving");
          away.mutate(item);
        },
        pending: press === "saving",
        // Said beside the row rather than in a toast. The row staying put is what
        // the reader looks at, and a word there says the click did not miss.
        failure: press instanceof Error ? press : null,
      };
    },
  };
}
