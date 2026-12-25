// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ComponentProps, type ReactNode, useId } from "react";
import {
  TaskDetailDialog,
  TaskDetailPanel,
} from "../../components/taskactions";
import { TaskMeta } from "../../components/taskmeta";
import { TheirMessage } from "../../components/theirmessage";
import { WorkDetailFold, WorkDetailVerbs } from "../../components/workdetail";
import { WorkText } from "../../components/worktext";
import { Modal } from "../../design-system/atoms";
import { DrawerBody, DrawerHead } from "../../design-system/drawerbands";
import { Heading } from "../../design-system/heading";
import { useActivity } from "../../lib/activityread";
import { useSourceOpener } from "../../lib/opensource";
import { useRecordHref } from "../../lib/recordhref";
import { useViewerZone } from "../../lib/viewerzone";
import {
  briefSubjectLabel,
  contactHref,
  employerOf,
  partyName,
  rowHref,
  subjectHref,
} from "../../lib/worklistcopy";
import {
  ActivityDetailPane,
  OpenActivityDrawer,
} from "../voice-knowledge/activitydrawer";
import { TaskSources, TaskStory, useTaskSourceCount } from "./taskexplanation";
import { PaneFacts, WorklistPane } from "./worklist.pane";
import { ConversationPanel } from "./worklist.pane.conversation";
import type { WorklistItem } from "./worklist.queries";
import { useRecordWays, WayLink } from "./worklist.row.ways";
import { useRowLine } from "./worklist.row.words";
import {
  RowVerbs,
  RowWhyFolded,
  TaskWhyFolded,
  WorklistWhy,
} from "./worklist.why";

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
}: PaneProps & Readonly<{ item?: WorklistItem }>) {
  const openerFor = useSourceOpener();
  if (props.home && item) {
    return <HomeTaskDetail {...props} item={item} openerFor={openerFor} />;
  }
  return (
    <TaskDetailPanel
      {...props}
      openerFor={openerFor}
      why={item && <WorklistWhy item={item} groundsShown plain />}
    />
  );
}

type PaneProps = Omit<
  ComponentProps<typeof TaskDetailPanel>,
  "openerFor" | "why"
>;

/**
 * A queue task on Home. Its explanation splits into the story and the rest,
 * both read from the one cached explanation.
 */
function HomeTaskDetail({
  item,
  home,
  ...props
}: PaneProps &
  Readonly<{
    item: WorklistItem;
    openerFor: ComponentProps<typeof TaskDetailPanel>["openerFor"];
  }>) {
  const own = useActivity(props.activityId).data?.source_activity_id;
  const sourceCount = useTaskSourceCount(item.id, own);
  const factsOnly = props.contactMode === "none";
  return (
    <TaskDetailPanel
      {...props}
      home={{
        ...home,
        story: <TaskStory taskId={item.id} factsOnly={factsOnly} />,
        why: <TaskWhyFolded item={item} factsOnly={factsOnly} />,
        sources: <TaskSources taskId={item.id} own={own} />,
        sourceCount,
      }}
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

// The pin is the list's own mark, and the source's state is on the row.
const ON_ITS_OWN = { allowPin: false, opensMail: false, unavailable: false };

/** The ways a row leads that no chip above links: a record with no name, a page that is no record. */
function UnnamedWays({ item }: Readonly<{ item: WorklistItem }>) {
  const listed = useRecordHref();
  const records = useRecordWays(item);
  const { contact, subject } = item;
  // A brief item's chips leave out the record that heads it.
  const about =
    subject?.label && !briefSubjectLabel(item) ? subjectHref(item) : undefined;
  const linked = [
    contact?.label && contactHref(contact),
    contact && employerOf(contact)?.href,
    about,
  ].map((href) => href && listed(href));
  const page = rowHref(item);
  const ways = records.some((way) => way.href === (page && listed(page)))
    ? records
    : [
        ...records,
        ...(page
          ? [{ href: listed(page), label: "worklist.verb.open" as const }]
          : []),
      ];
  const unnamed = ways.filter((way) => !linked.includes(way.href));
  if (unnamed.length === 0) return null;
  return (
    <div className="form-actions">
      {unnamed.map((way) => (
        <WayLink key={way.href} {...way} />
      ))}
    </div>
  );
}

/** What a row asks, opened beside the list with the reads its answer needs. */
export function ItemDetailModal({
  item,
  title,
  onClose,
}: Readonly<{ item: WorklistItem; title: string; onClose: () => void }>) {
  const titleId = useId();
  const listed = useRecordHref();
  // The list may cut its second line; here it stands whole.
  const { detail } = useRowLine(item, ON_ITS_OWN);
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
      <DrawerHead>
        <Heading size="large" id={titleId} className="t-h2" tabIndex={-1}>
          {title}
        </Heading>
        {detail && (
          <p className="t-body">
            <WorkText item={item} text={detail} />
          </p>
        )}
        <TaskMeta item={item} link={listed} />
      </DrawerHead>
      <DrawerBody className="form-stack">
        {/* The drawer covers the list, so it answers the row in place. */}
        <WorklistPane item={item} answer />
        <UnnamedWays item={item} />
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
  if (item.source === "customer_waiting" && item.email_summary)
    return (
      <WaitingMailPane item={item} mail={item.email_summary} beside={beside} />
    );
  return (
    <>
      {item.source === "meeting" || item.source === "meeting_outcome" ? (
        <ActivityDetailPane
          activityId={item.id}
          zone={zone}
          about={<WorklistWhy item={item} answer plain />}
        />
      ) : (
        <WorklistPane item={item} answer />
      )}
      <WorkDetailVerbs>{beside}</WorkDetailVerbs>
    </>
  );
}

/** A customer waits for our reply: their words, the answer, who they are, then the rest folded. */
function WaitingMailPane({
  item,
  mail,
  beside,
}: Readonly<{
  item: WorklistItem;
  mail: NonNullable<WorklistItem["email_summary"]>;
  beside?: ReactNode;
}>) {
  return (
    <>
      <TheirMessage
        id={mail.activity_id}
        name={partyName(item)}
        wrote={{ at: mail.occurred_at, precision: mail.occurred_precision }}
      />
      <WorkDetailVerbs>
        <RowVerbs item={item} />
        {beside}
      </WorkDetailVerbs>
      <PaneFacts item={item} />
      <WorkDetailFold>
        <RowWhyFolded item={item} />
        <ConversationPanel activityId={mail.activity_id} />
      </WorkDetailFold>
    </>
  );
}
