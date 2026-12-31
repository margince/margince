// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId, useState } from "react";
import { useAssignableUserOptions } from "../../components/assigneepicker";
import type { AssignedRecord } from "../../components/recordassignments.queries";
import { RosterFailedLine } from "../../components/roster";
import { Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { useFieldFaults } from "../../design-system/savepage";
import { Select } from "../../design-system/select";
import { useToast } from "../../design-system/toast";
import { useLocale, useT } from "../../i18n";
import { blankRequired } from "../../lib/problem";
import { useReassignTask } from "../../lib/worklistwrites";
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
  const { locale } = useLocale();
  const toast = useToast();
  const faultId = useId();
  const [faults, faultsRoot] = useFieldFaults<HTMLDivElement>();
  const [assignee, setAssignee] = useState("");
  // The task as it was when the form opened: a change under it is refused, so a
  // refusal closes the form.
  const [held] = useState(task);
  const { options, roster } = useAssignableUserOptions(true, records);
  const reassign = useReassignTask();
  const fault = faults.of("assignee");
  const handOver = () => {
    const blank = blankRequired(locale, { assignee: [undefined, assignee] });
    if (faults.show(blank)) return;
    void reassign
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
        () => {
          onClose();
          toast.show(t("worklist.manager.reassignFailed"), { tone: "danger" });
        },
      );
  };
  return (
    <div className="task-hand-over" ref={faultsRoot}>
      <Select
        className="task-hand-over-to"
        options={options.filter(({ value }) => value !== held.assigneeId)}
        value={assignee}
        onChange={(next) => {
          setAssignee(next);
          faults.edited("assignee");
        }}
        required
        aria-invalid={fault ? true : undefined}
        aria-describedby={fault ? faultId : undefined}
        placeholder={t("worklist.manager.reassignTo")}
        aria-label={t("worklist.manager.reassignTo")}
      />
      <Button variant="ghost" onClick={onClose}>
        {t("worklist.manager.cancel")}
      </Button>
      <Button variant="primary" pending={reassign.isPending} onClick={handOver}>
        {t("tasks.handOver")}
      </Button>
      <RosterFailedLine kind="user" roster={roster} />
      {fault && (
        <div className="task-hand-over-fault">
          <ErrorLine id={faultId}>{fault}</ErrorLine>
        </div>
      )}
    </div>
  );
}
