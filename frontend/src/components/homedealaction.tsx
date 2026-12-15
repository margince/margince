// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Calendar, ListPlus, Mail, Phone } from "lucide-react";
import { AppLink } from "../design-system/applink";
import { Button } from "../design-system/atoms";
import { useT } from "../i18n";
import { actionText, dealHref } from "../lib/homedealrow";
import type { HomeDealRow } from "../lib/homedeals";
import { replaceDial } from "../lib/urlstate";

const ACTION_ICON = {
  call: Phone,
  email: Mail,
  open_meeting_brief: Calendar,
  create_task: ListPlus,
} as const;

function ActionIcon({ kind }: Readonly<{ kind: string }>) {
  const Icon = ACTION_ICON[kind as keyof typeof ACTION_ICON];
  return Icon ? <Icon aria-hidden="true" /> : null;
}

/** The Home dial naming the tool the drawer opens on the item it shows. */
export const QUEUE_TOOL_PARAM = "queue_tool";

/** A tool the drawer opens over its pane: the meeting brief, Add task or the composer. */
export type QueueTool = "brief" | "plan" | "write";

const QUEUE_TOOLS: readonly QueueTool[] = ["brief", "plan", "write"];

/** The tool an address names, or none for a value no verb writes. */
export function queueToolOf(value: string | undefined): QueueTool | undefined {
  return QUEUE_TOOLS.find((tool) => tool === value);
}

type ActionKind = NonNullable<HomeDealRow["action"]>["kind"];

const DEAL_TOOL: Partial<Record<ActionKind, QueueTool>> = {
  open_meeting_brief: "brief",
  create_task: "plan",
};

/** The tool a deal's action opens in the drawer, where it opens one there. */
export function dealTool(row: HomeDealRow): QueueTool | undefined {
  return row.action ? DEAL_TOOL[row.action.kind] : undefined;
}

/** Written after the press: the drawer's own open would clear a tool asked before it. */
export function openWithTool(
  onPress: () => void,
  tool: QueueTool | undefined,
): void {
  onPress();
  if (tool) replaceDial(QUEUE_TOOL_PARAM, tool);
}

/** A Home row draws the deal's verb outlined and opens the drawer on it.
 * Nothing is sent from here. */
export function DealAction({
  row,
  onOpen,
  onOpenTask,
  className,
  onPress,
  onTool,
}: Readonly<{
  row: HomeDealRow;
  onOpen: () => void;
  onOpenTask: (taskId: string) => void;
  className?: string;
  /** Home's row: the press opens the drawer on this deal, whatever the action is. */
  onPress?: () => void;
  /** The drawer's pane: opens the brief or Add task the action names. */
  onTool?: (tool: QueueTool) => void;
}>) {
  const t = useT();
  const label = actionText(row, t);
  if (!row.action || !label) return null;
  const { kind } = row.action;
  const named = t("home.row.verbFor", { verb: label, title: row.name });
  const tool = dealTool(row);
  if (onPress) {
    return (
      <Button
        className={className}
        aria-label={named}
        onClick={() => {
          onOpen();
          openWithTool(onPress, tool);
        }}
      >
        <ActionIcon kind={kind} />
        {label}
      </Button>
    );
  }
  const taskId = kind === "open_task" ? row.action.task_id : undefined;
  if (taskId || (tool && onTool)) {
    return (
      <Button
        variant="primary"
        className={className}
        aria-label={named}
        onClick={() => {
          onOpen();
          if (taskId) onOpenTask(taskId);
          else if (tool) onTool?.(tool);
        }}
      >
        <ActionIcon kind={kind} />
        {label}
      </Button>
    );
  }
  return (
    <AppLink
      className={className ? `btn btn-primary ${className}` : "btn btn-primary"}
      href={dealHref(row)}
      aria-label={named}
      onClick={onOpen}
    >
      <ActionIcon kind={kind} />
      {label}
    </AppLink>
  );
}
