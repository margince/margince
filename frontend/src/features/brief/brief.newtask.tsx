// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { LogActivityAction } from "../../components/logactivity.action";
import { Plus } from "../../design-system/icons";
import { useCanWrite } from "../../lib/capability";
import { usePhoneViewport } from "../../lib/viewport";
import { worklistKey } from "../../lib/workkeys";

/**
 * Add task: a task of the reader's own, into their Worklist. Primary where it
 * is the only thing a clear day offers.
 */
export function NewTask({
  primary = false,
  compact = false,
}: Readonly<{
  primary?: boolean;
  /** On a phone the trigger is its plus alone, named for a screen reader. */
  compact?: boolean;
}>) {
  const phone = usePhoneViewport();
  const client = useQueryClient();
  const canCreate = useCanWrite("activity", "create");
  if (!canCreate) return null;
  return (
    <LogActivityAction
      askedKind="task"
      triggerIcon={<Plus aria-hidden="true" />}
      triggerVariant={primary ? "primary" : undefined}
      triggerIconOnly={compact && phone}
      onLogged={() => void client.invalidateQueries({ queryKey: worklistKey })}
    />
  );
}
