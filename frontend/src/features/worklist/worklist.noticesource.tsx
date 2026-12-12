// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The message or meeting a notice is about, opened beside the queue.
//
// An activity has no page of its own (`lib/entity.ts`), so `rowHref` gives a
// notice about one no address. It opens in the drawer for its kind instead.

import { useQueryClient } from "@tanstack/react-query";
import { type ReactNode, Suspense, useState } from "react";
import { lazy } from "../../i18n/lazy";
import { rowHref } from "../../lib/worklistcopy";
import { type WorklistItem, worklistKey } from "./worklist.queries";

// Task and meeting row ids are activity ids; other lanes must name their activity explicitly.
export function rowActivityId(item: WorklistItem): string | undefined {
  if (
    item.source === "task" ||
    item.source === "meeting" ||
    item.source === "meeting_outcome"
  )
    return item.id;
  const subject = item.source_record ?? item.subject;
  if (subject?.type !== "activity") {
    return undefined;
  }
  return subject.id;
}

export function rowSourceUnavailable(item: WorklistItem): boolean {
  const source = rowActivityId(item);
  return (
    ((item.source_record ?? item.subject)?.type === "activity" &&
      source === undefined) ||
    (source === undefined &&
      rowHref(item) === undefined &&
      item.actions.includes("open"))
  );
}

// The drawers load when the reader opens a row's source, not with the row.
const loadDrawers = () => import("./worklist.noticesource.drawers");
const OpenTaskSource = lazy(async () => ({
  default: (await loadDrawers()).OpenTaskSource,
}));
const SourceDrawer = lazy(async () => ({
  default: (await loadDrawers()).SourceDrawer,
}));

/** Open the current activity read beside the queue, keeping its filters and scroll position. */
export function useRowSource(item: WorklistItem): Readonly<{
  open?: () => void;
  unavailable: boolean;
  drawer: ReactNode;
}> {
  const [opened, setOpened] = useState<string | null>(null);
  const client = useQueryClient();
  const source = rowActivityId(item);
  return {
    open: source === undefined ? undefined : () => setOpened(source),
    unavailable: rowSourceUnavailable(item),
    // Mounted only while open, so a closed drawer keeps no read that refetches
    // on every window focus, once for each row a reader ever opened.
    drawer:
      opened === null ? null : (
        <Suspense fallback={null}>
          {item.source === "task" ? (
            <OpenTaskSource
              activityId={opened}
              item={item}
              onClose={() => setOpened(null)}
            />
          ) : (
            <SourceDrawer
              activityId={opened}
              item={item}
              onClose={() => setOpened(null)}
              onReplySent={() =>
                void client.invalidateQueries({ queryKey: worklistKey })
              }
            />
          )}
        </Suspense>
      ),
  };
}
