// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation } from "@tanstack/react-query";
import { createContext, useContext } from "react";
import type { components } from "../../api/schema";
import { useT } from "../../i18n";
import { readActivity } from "../../lib/activityread";

type Guard = components["schemas"]["FollowUpGuard"];
export const FollowUpContext = createContext<Guard | undefined>(undefined);
export function useFollowUpGuard() {
  return useContext(FollowUpContext);
}

// Restoring a held draft skips draft-email. Recheck on the press so it
// cannot reopen under an obsolete owner or after a customer has answered.
export function useCheckFollowUp() {
  const t = useT();
  const check = useMutation({
    mutationFn: async ({ guard, anchor }: { guard: Guard; anchor: string }) => {
      const task = await readActivity(guard.task_id, t);
      const current = task.follow_up_move;
      return (
        task.id === guard.task_id &&
        !task.is_done &&
        task.version === guard.task_version &&
        current?.task_id === guard.task_id &&
        current.task_version === guard.task_version &&
        current.action === "draft_reply" &&
        current.activity_id === anchor &&
        !current.blocker &&
        !current.blocked_reason &&
        current.basis?.source_activity_id === anchor &&
        current.basis.source_version === guard.source_version
      );
    },
  });
  return {
    pending: check.isPending,
    refused: check.isError || check.data === false,
    beforeOpen(guard: Guard | undefined, anchor: string, open: () => void) {
      if (!guard) return open();
      check.mutate(
        { guard, anchor },
        {
          onSuccess: (current) => {
            if (current) open();
          },
        },
      );
    },
  };
}
