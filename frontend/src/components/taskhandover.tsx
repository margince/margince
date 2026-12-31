// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import { Button } from "../design-system/atoms";
import { Select } from "../design-system/select";
import { useToast } from "../design-system/toast";
import { useT } from "../i18n";
import { useReassignTask } from "../lib/worklistwrites";
import { useAssignableUserOptions } from "./assigneepicker";
import type { AssignedRecord } from "./recordassignments.queries";
import { RosterFailedLine } from "./roster";
import "./taskhandover.css";

/** Hands one task to a colleague, in a form its row opens. */
export function TaskHandOver({
  task,
  records,
  onClose,
}: Readonly<{
  task: Readonly<{
    id: string;
    version: number | undefined;
    assigneeId?: string | null;
  }>;
  /** The records whose named colleagues lead the list. */
  records: readonly AssignedRecord[];
  onClose: () => void;
}>) {
  const t = useT();
  const toast = useToast();
  const [assignee, setAssignee] = useState("");
  // The task as it was when the form opened: a change under it is refused.
  const [held] = useState(task);
  const { options, roster } = useAssignableUserOptions(true, records);
  const reassign = useReassignTask();
  const handOver = () =>
    reassign
      .mutateAsync({
        activityId: held.id,
        version: held.version,
        assigneeId: assignee,
      })
      .then(
        () => {
          onClose();
          toast.show(t("worklist.manager.reassigned"));
        },
        () =>
          toast.show(t("worklist.manager.reassignFailed"), { tone: "danger" }),
      );
  return (
    <div className="task-hand-over">
      <Select
        className="task-hand-over-to"
        options={options.filter(({ value }) => value !== held.assigneeId)}
        value={assignee}
        onChange={setAssignee}
        placeholder={t("worklist.manager.reassignTo")}
        aria-label={t("worklist.manager.reassignTo")}
      />
      <Button variant="ghost" onClick={onClose}>
        {t("worklist.manager.cancel")}
      </Button>
      <Button
        variant="primary"
        disabled={assignee === ""}
        pending={reassign.isPending}
        onClick={() => void handOver()}
      >
        {t("tasks.handOver")}
      </Button>
      <RosterFailedLine kind="user" roster={roster} />
    </div>
  );
}
