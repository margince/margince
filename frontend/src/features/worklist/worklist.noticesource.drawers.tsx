// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The drawers a queue row opens on its source. A module of their own, so the
// row loads them only when the reader opens one.

import { useTaskUpdate } from "../../components/taskactions";
import { TASK_QUEUE_KEY } from "../../lib/activitykeys";
import { useActivity } from "../../lib/activityread";
import { useCanWrite } from "../../lib/capability";
import { useViewerZone } from "../../lib/viewerzone";
import { OpenEmailDrawer } from "../mail/openemaildrawer";
import { OpenActivityDrawer } from "../voice-knowledge/activitydrawer";
import { TaskDetailModal } from "./taskdetailmodal";
import { type WorklistItem, worklistKey } from "./worklist.queries";
import { WorklistWhy } from "./worklist.why";

export function OpenTaskSource({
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
export function SourceDrawer({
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
