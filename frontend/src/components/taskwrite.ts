// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type QueryKey,
  useIsMutating,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { ifMatch, requireVersion } from "../api/version";
import { useToast } from "../design-system/toast";
import { useT } from "../i18n";
import { useCompanyZone } from "../lib/companyzone";
import { hideHomeRows } from "../lib/homerows";
import { noteHomeTaskDone } from "../lib/installhint";
import { problemCodeOf, unwrap } from "../lib/problem";
import { useRoute } from "../lib/router";
import {
  completeFailureKey,
  refetchAfterDone,
  refetchAfterWrite,
  refreshMovedTask,
} from "../lib/taskwritefollowup";
import { worklistKey } from "../lib/workkeys";
import { useCompleteTask } from "./taskcomplete";

type TaskPatch = {
  id: string;
  // The version the press was decided against. Every verb on a task goes
  // through this one mutation, so pinning it here pins all four at once.
  // Unpinned, two contacts could each complete one task and be told it worked.
  version: number | undefined;
  body: {
    is_done?: boolean;
    due_at?: string;
    remind_at?: string | null;
    remind_intent?: components["schemas"]["IntentTime"];
  };
};

// Every task write carries this key, so any control can see a write in flight.
const TASK_WRITE = ["task-write"] as const;

export function useTaskUpdate(invalidateKeys: readonly QueryKey[]) {
  const t = useT();
  const queryClient = useQueryClient();
  const companyZone = useCompanyZone();
  return useMutation({
    mutationKey: TASK_WRITE,
    mutationFn: async (input: TaskPatch) => {
      const data = unwrap(
        await api.PATCH("/activities/{id}", {
          params: {
            path: { id: input.id },
            ...ifMatch(requireVersion(input.version)),
          },
          body: input.body,
        }),
        t,
      );
      if (input.body.due_at && data) {
        await refreshMovedTask(queryClient, invalidateKeys, data, companyZone);
      }
      // The version the write PRODUCED, answered so a follow-on press has one.
      // An undo re-sending the version the row was drawn at would be refused as
      // skew by the very write it is undoing.
      return data?.version;
    },
    // A completed task leaves Home at once; every other edit keeps its row.
    onMutate: (input) =>
      input.body.is_done
        ? hideHomeRows(queryClient, [{ source: "task", id: input.id }])
        : undefined,
    // Returned, so the mutation stays pending until the reads have landed.
    // Until then the row keeps the version it was fetched at. A second press
    // in that window would re-send it and be refused as skew.
    onSuccess: (_data, input) =>
      input.body.due_at
        ? undefined
        : input.body.is_done
          ? refetchAfterDone(queryClient, invalidateKeys, input.id)
          : refetchAfterWrite(queryClient, invalidateKeys, input.id),
    onSettled: (_data, _error, _input, settle) => settle?.(),
    // A stale press is not a failed one: the task moved on under it, so the
    // reads are refreshed to show where it is now.
    onError: (error, input) => {
      if (problemCodeOf(error) === "version_skew") {
        return refetchAfterWrite(queryClient, invalidateKeys, input.id);
      }
    },
  });
}

/**
 * A task's Done write, shared by every control that offers it. `alsoRefresh`
 * names the reads the control's own screen shows the task through.
 */
export function useTaskDone(
  id: string,
  version: number | undefined,
  alsoRefresh: readonly QueryKey[] = [],
) {
  const t = useT();
  const toast = useToast();
  const onHome = useRoute().screen === "home";
  const update = useTaskUpdate([worklistKey, ...alsoRefresh]);
  // A rejected PATCH otherwise leaves the control idle with nothing on screen
  // to say so, and the reader has no reason to try again.
  const complete = useCompleteTask(update, (error) =>
    toast.show(t(completeFailureKey(error)), { tone: "danger" }),
  );
  // Two Done controls on one card send one write: the second press would
  // re-send the version the first one has just spent.
  const writing =
    useIsMutating({
      mutationKey: TASK_WRITE,
      predicate: (mutation) => writes(mutation.state.variables, id),
    }) > 0;
  return {
    pending: writing,
    complete: finish,
  };

  async function finish() {
    if (writing) return false;
    const completed = await complete(id, version);
    if (completed && onHome) noteHomeTaskDone();
    return completed;
  }
}

function writes(variables: unknown, id: string): boolean {
  return (
    typeof variables === "object" &&
    variables !== null &&
    "id" in variables &&
    variables.id === id
  );
}
