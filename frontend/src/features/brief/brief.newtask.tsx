// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { LogActivityAction } from "../../components/logactivity.action";
import { Plus } from "../../design-system/icons";
import { useCanWrite } from "../../lib/capability";
import { worklistKey } from "../../lib/workkeys";

/**
 * Add task: a task of the reader's own, into their Worklist. Primary where it
 * is the only thing a clear day offers, a plain link in the paper's head.
 */
export function NewTask({
  variant,
}: Readonly<{ variant?: "primary" | "link" }>) {
  const client = useQueryClient();
  const canCreate = useCanWrite("activity", "create");
  if (!canCreate) return null;
  return (
    <LogActivityAction
      askedKind="task"
      triggerIcon={<Plus aria-hidden="true" />}
      triggerVariant={variant}
      onLogged={() => void client.invalidateQueries({ queryKey: worklistKey })}
    />
  );
}
