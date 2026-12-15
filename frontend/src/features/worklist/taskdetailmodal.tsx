// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ComponentProps } from "react";
import {
  TaskDetailDialog,
  TaskDetailPanel,
} from "../../components/taskactions";
import { useSourceOpener } from "../../lib/opensource";
import { useViewerZone } from "../../lib/viewerzone";
import {
  ActivityDetailPane,
  OpenActivityDrawer,
} from "../voice-knowledge/activitydrawer";
import { WorklistPane } from "./worklist.pane";
import type { WorklistItem } from "./worklist.queries";
import { WorklistWhy } from "./worklist.why";

/** A task opened where it was listed, with its source one click away. */
export function TaskDetailModal({
  item,
  ...props
}: Omit<ComponentProps<typeof TaskDetailDialog>, "openerFor" | "why"> &
  // The row the task was opened from, when it was opened from one.
  Readonly<{ item?: WorklistItem }>) {
  const openerFor = useSourceOpener();
  return (
    <TaskDetailDialog
      {...props}
      openerFor={openerFor}
      why={item && <WorklistWhy item={item} groundsShown plain />}
    />
  );
}

/**
 * A task shown where it is read, in a panel with no window around it: Home's
 * drawer puts it beside the queue. The bands are the host's.
 */
export function TaskDetailPane({
  item,
  ...props
}: Omit<ComponentProps<typeof TaskDetailPanel>, "openerFor" | "why"> &
  Readonly<{ item?: WorklistItem }>) {
  const openerFor = useSourceOpener();
  return (
    <TaskDetailPanel
      {...props}
      openerFor={openerFor}
      why={item && <WorklistWhy item={item} groundsShown plain />}
    />
  );
}

/**
 * A meeting opened from the row that asks for its outcome: the meeting itself,
 * under what the row asks and the row's own verbs.
 */
export function MeetingDetailModal({
  item,
  onClose,
}: Readonly<{ item: WorklistItem; onClose: () => void }>) {
  const zone = useViewerZone();
  return (
    <OpenActivityDrawer
      activityId={item.id}
      zone={zone}
      onClose={onClose}
      about={<WorklistWhy item={item} answer />}
    />
  );
}

/** One activity, opened by its id alone, as a meeting title on Home opens it. */
export function ActivityDetailModal({
  activityId,
  onClose,
}: Readonly<{ activityId: string; onClose: () => void }>) {
  const zone = useViewerZone();
  return (
    <OpenActivityDrawer activityId={activityId} zone={zone} onClose={onClose} />
  );
}

/** The queue already owns the drawer. Keep each answer beside its record. */
export function WorklistDetailPane({ item }: Readonly<{ item: WorklistItem }>) {
  const zone = useViewerZone();
  if (item.source !== "meeting" && item.source !== "meeting_outcome") {
    return <WorklistPane item={item} answer />;
  }
  return (
    <ActivityDetailPane
      activityId={item.id}
      zone={zone}
      about={<WorklistWhy item={item} answer plain />}
    />
  );
}
