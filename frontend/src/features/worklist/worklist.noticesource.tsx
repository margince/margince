// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What a row opens over the queue: the task, meeting or message it is about, and
// for any other row its details.
//
// An activity has no page of its own (`lib/entity.ts`), so `rowHref` gives a
// notice about one no address. It opens in the drawer for its kind instead.

import { useQueryClient } from "@tanstack/react-query";
import { type ReactNode, Suspense, useState } from "react";
import { lazyWhenAsked } from "../../components/lazywhenasked";
import { useTaskUpdate } from "../../components/taskactions";
import { lazy } from "../../i18n/lazy";
import { TASK_QUEUE_KEY } from "../../lib/activitykeys";
import { useActivity } from "../../lib/activityread";
import { useCanWrite } from "../../lib/capability";
import { useViewerZone } from "../../lib/viewerzone";
import { rowHref } from "../../lib/worklistcopy";
import { itemWorkWords, useWorkWords } from "../../lib/workrow";
import { type WorklistItem, worklistKey } from "./worklist.queries";
import { WorklistWhy } from "./worklist.why";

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
const TaskDetailModal = lazy(async () => ({
  default: (await import("./taskdetailmodal")).TaskDetailModal,
}));
const ItemDetailModal = lazy(async () => ({
  default: (await import("./taskdetailmodal")).ItemDetailModal,
}));
const OpenEmailDrawer = lazyWhenAsked(
  async () => ({
    default: (await import("../mail/openemaildrawer")).OpenEmailDrawer,
  }),
  (props) => Boolean(props.activityId),
);
const OpenActivityDrawer = lazyWhenAsked(
  async () => ({
    default: (await import("../voice-knowledge/activitydrawer"))
      .OpenActivityDrawer,
  }),
  (props) => Boolean(props.activityId),
);

// A row that is an activity of its own opens with its reasons beside it.
const EXPLAINED: ReadonlySet<WorklistItem["source"]> = new Set<
  WorklistItem["source"]
>(["task", "meeting", "meeting_outcome"]);

/** What pressing a row opens over the list, which keeps its filters and place. */
export function useRowSource(item: WorklistItem): Readonly<{
  /** The task, meeting or message the row is about, else the row's details. */
  open: () => void;
  /** The row's details, whatever its press opens. */
  details: () => void;
  /** Whether `open` says why the row is listed. */
  explained: boolean;
  unavailable: boolean;
  drawer: ReactNode;
}> {
  const [opened, setOpened] = useState<"source" | "details" | null>(null);
  const client = useQueryClient();
  // A privacy duty is discharged from its details, whatever recorded it.
  const activity =
    item.source === "notice_case" ? undefined : rowActivityId(item);
  const close = () => setOpened(null);
  const details = () => setOpened("details");
  const source = opened === "source" ? activity : undefined;
  return {
    open: activity === undefined ? details : () => setOpened("source"),
    details,
    explained: activity === undefined || EXPLAINED.has(item.source),
    unavailable: rowSourceUnavailable(item),
    // Mounted only while open, so a closed drawer keeps no read that refetches
    // on every window focus, once for each row a reader ever opened.
    drawer: opened && (
      <Suspense fallback={null}>
        {source === undefined && <NamedDetail item={item} onClose={close} />}
        {source !== undefined && item.source === "task" && (
          <OpenTaskSource activityId={source} item={item} onClose={close} />
        )}
        {source !== undefined && item.source !== "task" && (
          <SourceDrawer
            activityId={source}
            item={item}
            onClose={close}
            onReplySent={() =>
              void client.invalidateQueries({ queryKey: worklistKey })
            }
          />
        )}
      </Suspense>
    ),
  };
}

/** The row's drawer, headed by whom the row names. */
function NamedDetail({
  item,
  onClose,
}: Readonly<{ item: WorklistItem; onClose: () => void }>) {
  const { who } = itemWorkWords(item, useWorkWords());
  return <ItemDetailModal item={item} title={who} onClose={onClose} />;
}

function OpenTaskSource({
  activityId,
  item,
  onClose,
}: Readonly<{
  activityId: string;
  item: WorklistItem;
  onClose: () => void;
}>) {
  const canUpdate = useCanWrite("activity", "update");
  const update = useTaskUpdate([worklistKey, TASK_QUEUE_KEY, ["activities"]]);
  return (
    <TaskDetailModal
      activityId={activityId}
      item={item}
      readOnly={!canUpdate}
      update={update}
      onClose={onClose}
    />
  );
}

/**
 * A mail in the email drawer, anything else in the activity drawer.
 *
 * The row knows only that its subject is an activity. The kind comes from the
 * activity read, which also decides what this reader may see. Its answer goes
 * down to the drawer, so the activity is read once. A failed read goes to the
 * activity drawer, which says so and offers a retry.
 */
function SourceDrawer({
  activityId,
  item,
  onClose,
  onReplySent,
}: Readonly<{
  activityId: string;
  item: WorklistItem;
  onClose: () => void;
  onReplySent: () => void;
}>) {
  const read = useActivity(activityId);
  const answered = read.data !== undefined || read.isError;
  const email = read.data?.kind === "email";
  const zone = useViewerZone();
  return (
    <>
      <OpenEmailDrawer
        activityId={answered && email ? activityId : null}
        zone={zone}
        onClose={onClose}
        onReplySent={onReplySent}
        activity={read.data}
      />
      <OpenActivityDrawer
        activityIsLive
        activityId={answered && !email ? activityId : null}
        zone={zone}
        onClose={onClose}
        activity={read.data}
        about={<WorklistWhy item={item} answer />}
      />
    </>
  );
}
