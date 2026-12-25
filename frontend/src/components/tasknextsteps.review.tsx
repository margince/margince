// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { Button } from "../design-system/atoms";
import { linkVerb } from "../design-system/callaction";
import { ClipboardCheck } from "../design-system/icons";
import { activityDay } from "../format/activitywhen";
import { useLocale, useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { guardedReply, useChannelReply } from "../lib/channelreply";
import { intentAbout } from "../lib/compose.intent";
import { ENTITY } from "../lib/entity";
import { valueFor } from "../lib/labelfor";
import { type Route, routeHash } from "../lib/router";
import { conversationLabel, threadMove } from "../lib/salesactions";
import { taskTypeOf } from "../lib/tasktype";
import { useViewerZone } from "../lib/viewerzone";

import { mostSpecificFirst } from "./recordlinks";

type Activity = components["schemas"]["Activity"];

// The source system of the task the overnight review files on a quiet deal.
const OVERNIGHT_REVIEW = "overnight-reconcile";

export function isOvernightFollowUp(task: Activity): boolean {
  return (
    task.source_system === OVERNIGHT_REVIEW &&
    taskTypeOf(task) === "review" &&
    !!task.follow_up_move &&
    threadMove(task.follow_up_move)
  );
}

export function FollowUpDraft({ task }: Readonly<{ task: Activity }>) {
  const deal = task.links?.find((link) => link.entity_type === "deal");
  if (!deal) return null;
  const move = task.follow_up_move;
  const current =
    move?.task_id === task.id &&
    move.task_version === task.version &&
    (!!move.blocker || move.activity_id === task.source_activity_id) &&
    !task.is_done;
  return (
    <ReviewConversation
      dealId={deal.entity_id}
      subject={task.subject}
      move={current ? move : undefined}
      filled
    />
  );
}

export function ReviewConversation({
  move,
  onOpenTask,
  dealId,
  subject,
  filled,
}: Readonly<{
  move?: components["schemas"]["WorklistMove"] | null;
  onOpenTask?: (id: string) => void;
  dealId: string;
  subject?: string | null;
  /** The draft is the panel's one main step. */
  filled?: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const evidence = move?.basis;
  const caption = evidence && (
    <small>
      {t(
        move.direction === "outbound"
          ? "task.followUp.sent"
          : move.direction === "inbound"
            ? "task.followUp.received"
            : "task.followUp.email",
        {
          when: activityDay(
            evidence.source_at,
            evidence.source_precision,
            locale,
            zone,
          ),
        },
      )}
    </small>
  );
  const channelReply = useChannelReply();
  const reply = guardedReply(move);
  if (move && !threadMove(move)) return null;
  const label = t(conversationLabel(move?.intent, true));
  if (
    channelReply &&
    reply &&
    !move?.blocked_reason &&
    (move?.intent === "reply" || move?.intent === "follow_up")
  ) {
    return (
      <>
        {caption}
        {channelReply({
          activityId: reply.activityId,
          kind: "email",
          entityType: "deal",
          entityId: dealId,
          prepared: {
            label,
            intent: intentAbout(t("task.next.draftIntent"), subject),
            guard: reply.guard,
            filled,
          },
        })}
      </>
    );
  }
  const taskId = move?.task_id;
  return (
    <>
      {caption}
      <Button
        variant={filled ? "ai" : "aiQuiet"}
        reason={move?.blocked_reason ?? t(reviewReason(move?.blocker))}
      >
        {label}
      </Button>
      {taskId && onOpenTask && (
        <Button onClick={() => onOpenTask(taskId)}>
          {subject || t("deal360.openTask")}
        </Button>
      )}
    </>
  );
}

function reviewReason(reason?: string | null): MessageKey {
  switch (reason) {
    case "source_unavailable":
    case "ambiguous_recipient":
    case "unknown_direction":
    case "cannot_send":
    case "no_longer_waiting":
      return `task.followUp.${reason}`;
    default:
      return "worklist.ask.task_unchecked";
  }
}

const REVIEW_VERBS: Readonly<
  Record<components["schemas"]["ActivityLink"]["entity_type"], MessageKey>
> = {
  lead: "task.next.reviewLead",
  deal: "task.next.reviewDeal",
  project: "task.next.reviewProject",
  contact: "task.next.reviewContact",
  company: "task.next.reviewCompany",
};

export type ReviewRecord = Readonly<{ verb: MessageKey; route: Route }>;

/** The most specific record the task is filed on, the one to check. */
export function reviewRecord(task: Activity): ReviewRecord | undefined {
  const record = mostSpecificFirst(task.links ?? [])[0];
  if (!record) return undefined;
  const verb = valueFor(REVIEW_VERBS, record.entity_type, undefined);
  const entity = valueFor(ENTITY, record.entity_type, undefined);
  return verb && entity
    ? { verb, route: entity.route(record.entity_id) }
    : undefined;
}

export function ReviewStep({ record }: Readonly<{ record: ReviewRecord }>) {
  const t = useT();
  return linkVerb(
    routeHash(record.route),
    <ClipboardCheck aria-hidden="true" />,
    t(record.verb),
    undefined,
    "btn btn-primary",
  );
}
