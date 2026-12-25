// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AppLink } from "../design-system/applink";
import { Button } from "../design-system/atoms";
import { Calendar, Mail, Phone } from "../design-system/icons";
import { useT } from "../i18n";
import { actionText, dealHref } from "../lib/homedealrow";
import type { HomeDealRow } from "../lib/homedeals";
import { threadMove } from "../lib/salesactions";

import { ReviewConversation } from "./tasknextsteps.review";

const ACTION_ICON = {
  call: Phone,
  email: Mail,
  open_meeting_brief: Calendar,
} as const;

function ActionIcon({ kind }: Readonly<{ kind: string }>) {
  const Icon = ACTION_ICON[kind as keyof typeof ACTION_ICON];
  return Icon ? <Icon aria-hidden="true" /> : null;
}

export function dealConversation(
  row: HomeDealRow,
  onOpenTask: (taskId: string) => void,
  filled?: boolean,
) {
  if (
    !row.private_check &&
    !row.pause_ends_at &&
    !row.source.delivery_issue &&
    row.action?.task_id &&
    row.action.follow_up_move &&
    threadMove(row.action.follow_up_move) &&
    row.action.task_id === row.action.follow_up_move.task_id
  ) {
    return (
      <ReviewConversation
        dealId={row.id}
        subject={row.action.task_subject}
        move={row.action.follow_up_move}
        onOpenTask={onOpenTask}
        filled={filled}
      />
    );
  }
  return null;
}

/**
 * The deal's one main action, as its row and its panel both draw it. A call or a
 * mail opens the deal; a task opens the task. Nothing is sent from here.
 */
export function DealAction({
  row,
  onOpen,
  onOpenTask,
  className,
  onPress,
  fallback,
  draftFilled,
}: Readonly<{
  row: HomeDealRow;
  onOpen: () => void;
  onOpenTask: (taskId: string) => void;
  className?: string;
  /** Home's row: the press opens the drawer on this deal, whatever the action is. */
  onPress?: () => void;
  fallback?: boolean;
  /** The draft is the panel's one main step, so it is filled as a call is. */
  draftFilled?: boolean;
}>) {
  const t = useT();
  const conversation = dealConversation(row, onOpenTask, draftFilled);
  if (conversation) return conversation;
  const label =
    actionText(row, t) ?? (fallback ? t("deal.openDeal") : undefined);
  if (!label) return null;
  if (row.action && onPress) {
    return (
      <Button
        variant="primary"
        className={className}
        aria-label={t("home.row.verbFor", { verb: label, title: row.name })}
        onClick={() => {
          onOpen();
          onPress();
        }}
      >
        <ActionIcon kind={row.action.kind} />
        {label}
      </Button>
    );
  }
  if (row.action?.kind === "open_task" && row.action.task_id) {
    const taskId = row.action.task_id;
    return (
      <Button
        variant="primary"
        className={className}
        aria-label={t("home.row.verbFor", { verb: label, title: row.name })}
        onClick={() => {
          onOpen();
          onOpenTask(taskId);
        }}
      >
        <ActionIcon kind={row.action.kind} />
        {label}
      </Button>
    );
  }
  return (
    <AppLink
      className={className ? `btn btn-primary ${className}` : "btn btn-primary"}
      href={dealHref(row)}
      aria-label={t("home.row.verbFor", { verb: label, title: row.name })}
      onClick={onOpen}
    >
      {row.action && <ActionIcon kind={row.action.kind} />}
      {label}
    </AppLink>
  );
}
