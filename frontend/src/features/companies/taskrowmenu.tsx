// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { QueryKey } from "@tanstack/react-query";
import { useState } from "react";
import {
  TaskReminderLines,
  useRemindsReader,
} from "../../components/taskreminder";
import { useTaskUpdate } from "../../components/taskwrite";
import { Button, OverflowMenu, PendingBody } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { useT } from "../../i18n";
import { useActivity } from "../../lib/activityread";

/** What a reader who may change a task does with it from its row. */
export function TaskRowMenu({
  task,
  refresh,
  onHandOver,
  onOpen,
}: Readonly<{
  task: Readonly<{ id: string; subject: string; assigneeId?: string | null }>;
  /** The reads a reminder changes. */
  refresh: readonly QueryKey[];
  onHandOver: () => void;
  onOpen: () => void;
}>) {
  const t = useT();
  const reminds = useRemindsReader(task.assigneeId);
  return (
    <OverflowMenu
      label={t("record.moreActionsFor", { subject: task.subject })}
      bare
      glyphs="action"
    >
      <Button action="handOver" onClick={onHandOver}>
        {t("tasks.handOver")}
      </Button>
      {reminds && <RemindLine taskId={task.id} refresh={refresh} />}
      <Button action="open" onClick={onOpen}>
        {t("deal360.openTask")}
      </Button>
    </OverflowMenu>
  );
}

type RemindProps = Readonly<{ taskId: string; refresh: readonly QueryKey[] }>;

function RemindLine(props: RemindProps) {
  const t = useT();
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button
        action="remind"
        aria-expanded={open}
        onClick={() => setOpen((was) => !was)}
      >
        {t("tasks.remind.menu")}
      </Button>
      {open && <RemindChoices {...props} />}
    </>
  );
}

// A row carries no reminder, so the task is read once the line opens.
function RemindChoices({ taskId, refresh }: RemindProps) {
  const t = useT();
  const task = useActivity(taskId);
  const update = useTaskUpdate(refresh);
  if (task.data) return <TaskReminderLines task={task.data} update={update} />;
  return (
    <>
      {task.isPending && <PendingBody label={t("tasks.detailLoading")} />}
      <ErrorLine error={task.error} />
    </>
  );
}
