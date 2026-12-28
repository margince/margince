// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ComponentProps, type ReactNode, useId } from "react";
import { listedRecord, useItemHead } from "../../components/itemhead";
import {
  TaskDetailDialog,
  TaskDetailPanel,
} from "../../components/taskactions";
import type { TaskHomeLook } from "../../components/taskdetail.home";
import { WorkDetailHead } from "../../components/workdetail";
import { WorkText } from "../../components/worktext";
import { Modal } from "../../design-system/atoms";
import { DrawerBody, DrawerHead } from "../../design-system/drawerbands";
import { useActivity } from "../../lib/activityread";
import { useSourceOpener } from "../../lib/opensource";
import { useViewerZone } from "../../lib/viewerzone";
import { itemWorkWords, useWorkWords } from "../../lib/workrow";
import {
  ActivityDetailPane,
  OpenActivityDrawer,
} from "../voice-knowledge/activitydrawer";
import { ItemBody, MeetingAbout, RowDetailActs, WhyNowSay } from "./itemdetail";
import { TaskSources, TaskStory, useTaskSourceCount } from "./taskexplanation";
import type { WorklistItem } from "./worklist.queries";
import { opensMessage, useWhyNow } from "./worklist.row.words";
import { RowVerbs, TaskWhyFolded } from "./worklist.why";

/**
 * A task opened where it was listed, with its source one click away. From a row
 * of the Worklist it reads as in Home's panel; a record page has no row.
 */
export function TaskDetailModal({
  item,
  ...props
}: Omit<ComponentProps<typeof TaskDetailDialog>, "openerFor" | "why" | "home"> &
  // The row the task was opened from, when it was opened from one.
  Readonly<{ item?: WorklistItem }>) {
  const openerFor = useSourceOpener();
  if (item)
    return <RowTaskModal {...props} item={item} openerFor={openerFor} />;
  return <TaskDetailDialog {...props} openerFor={openerFor} />;
}

function RowTaskModal({
  item,
  ...props
}: Omit<ComponentProps<typeof TaskDetailDialog>, "why" | "home"> &
  Readonly<{ item: WorklistItem }>) {
  const { who, step, time } = itemWorkWords(item, useWorkWords());
  const home = useTaskLook(item, props.contactMode, {
    // Without a title on the row the task's own subject names it.
    title: item.title && <WorkText item={item} text={step ?? who} />,
    when: time && {
      text: time.spoken,
      urgent: time.late === true,
      at: item.due_at,
    },
    ...listedRecord(item),
  });
  return <TaskDetailDialog {...props} home={home} />;
}

/**
 * A task shown where it is read, in a panel with no window around it: Home's
 * drawer puts it beside the queue. The bands are the host's.
 */
export function TaskDetailPane({
  item,
  ...props
}: Omit<ComponentProps<typeof TaskDetailPanel>, "openerFor" | "why" | "home"> &
  Readonly<{ item?: WorklistItem; home: TaskHomeLook }>) {
  const openerFor = useSourceOpener();
  if (item)
    return <HomeTaskDetail {...props} item={item} openerFor={openerFor} />;
  return <TaskDetailPanel {...props} openerFor={openerFor} />;
}

function HomeTaskDetail({
  item,
  home,
  ...props
}: ComponentProps<typeof TaskDetailPanel> &
  Readonly<{ item: WorklistItem; home: TaskHomeLook }>) {
  const look = useTaskLook(item, props.contactMode, home);
  return <TaskDetailPanel {...props} home={look} />;
}

/**
 * What the list adds to the task's own details. Its explanation splits into the
 * story and the rest, both read from the one cached explanation.
 */
function useTaskLook(
  item: WorklistItem,
  contactMode: ComponentProps<typeof TaskDetailPanel>["contactMode"],
  look: TaskHomeLook,
): TaskHomeLook {
  const own = useActivity(item.id).data?.source_activity_id;
  const sourceCount = useTaskSourceCount(item.id, own);
  const factsOnly = contactMode === "none";
  return {
    ...look,
    story: <TaskStory taskId={item.id} factsOnly={factsOnly} />,
    why: <TaskWhyFolded item={item} factsOnly={factsOnly} />,
    sources: <TaskSources taskId={item.id} own={own} />,
    sourceCount,
  };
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
      about={<RowMeetingAbout item={item} />}
    />
  );
}

/** What the list row says of its meeting or message, with the row's own verbs. */
export function RowMeetingAbout({ item }: Readonly<{ item: WorklistItem }>) {
  const why = useWhyNow(item);
  return (
    <MeetingAbout item={item} why={why} acts={<RowDetailActs item={item} />} />
  );
}

/** What a row asks, opened beside the list with the reads its answer needs. */
export function ItemDetailModal({
  item,
  onClose,
}: Readonly<{ item: WorklistItem; onClose: () => void }>) {
  const titleId = useId();
  const why = useWhyNow(item);
  const { head } = useItemHead(item);
  return (
    <Modal
      open
      onClose={onClose}
      labelledBy={titleId}
      intent="drawer"
      fit
      // The verbs arrive with a read, so the first control on opening is no answer.
      initialFocusTo={() => document.getElementById(titleId)}
    >
      <DrawerHead className="work-detail">
        <WorkDetailHead titleId={titleId} {...head} />
        <WhyNowSay item={item} why={why} />
      </DrawerHead>
      <DrawerBody className="work-detail">
        {/* The drawer covers the list, so it answers the row in place. */}
        <ItemBody
          item={item}
          acts={<RowDetailActs item={item} />}
          face={{ now: true, waits: why.waits }}
        />
      </DrawerBody>
    </Modal>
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
export function WorklistDetailPane({
  item,
  beside,
}: Readonly<{
  item: WorklistItem;
  /** The host's own verbs for the row. */
  beside?: ReactNode;
}>) {
  const zone = useViewerZone();
  const why = useWhyNow(item);
  const acts =
    item.source === "batch" ? beside : <RowVerbs item={item} beside={beside} />;
  if (item.source === "meeting" || item.source === "meeting_outcome")
    return (
      <ActivityDetailPane
        activityId={item.id}
        zone={zone}
        about={<MeetingAbout item={item} why={why} acts={acts} />}
      />
    );
  // The host's own line counts a customer's wait over their open message.
  return (
    <ItemBody item={item} acts={acts} face={{ waits: opensMessage(item) }} />
  );
}
