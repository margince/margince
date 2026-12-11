// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import { LogActivityAction } from "../../components/logactivity.action";
import { useCanWrite } from "../../lib/capability";
import { worklistKey } from "../../lib/workkeys";

/** Add task on Home's head: a task of the reader's own, into their Worklist. */
export function NewTask() {
  const client = useQueryClient();
  const canCreate = useCanWrite("activity", "create");
  if (!canCreate) return null;
  return (
    <LogActivityAction
      askedKind="task"
      triggerIcon={<Plus aria-hidden="true" />}
      onLogged={() => void client.invalidateQueries({ queryKey: worklistKey })}
    />
  );
}
