// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Calendar, Mail, Phone } from "lucide-react";
import { AppLink } from "../../design-system/applink";
import { Button } from "../../design-system/atoms";
import { useT } from "../../i18n";
import type { HomeDealRow } from "../../lib/homedeals";
import { actionText, dealHref } from "./home.dealrow";

const ACTION_ICON = {
  call: Phone,
  email: Mail,
  open_meeting_brief: Calendar,
} as const;

function ActionIcon({ kind }: Readonly<{ kind: string }>) {
  const Icon = ACTION_ICON[kind as keyof typeof ACTION_ICON];
  return Icon ? <Icon aria-hidden="true" /> : null;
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
}: Readonly<{
  row: HomeDealRow;
  onOpen: () => void;
  onOpenTask: (taskId: string) => void;
  className?: string;
}>) {
  const t = useT();
  const label = actionText(row, t);
  if (!row.action || !label) return null;
  if (row.action.kind === "open_task" && row.action.task_id) {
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
      <ActionIcon kind={row.action.kind} />
      {label}
    </AppLink>
  );
}
