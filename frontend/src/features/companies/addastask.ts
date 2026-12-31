// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  hashKey,
  type QueryKey,
  useMutation,
  useMutationState,
  useQueryClient,
} from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { ifMatch, requireVersion } from "../../api/version";
import { useActivityGate, writableTarget } from "../../components/activitygate";
import { useToast } from "../../design-system/toast";
import { useT } from "../../i18n";
import { taskWriteKeys } from "../../lib/activitykeys";
import { problemMessageOf, unwrap } from "../../lib/problem";
import { useSeatUndo } from "../../lib/seatundo";
import { refetchAfterWrite } from "../../lib/taskwritefollowup";
import { worklistKey } from "../../lib/workkeys";

type Activity = components["schemas"]["Activity"];
type CreateTaskRequest = components["schemas"]["CreateTaskRequest"];

/** One press of "Add task" on something the page lists. */
export type AddAsTask = Readonly<{
  /** The row the press was on, so only that row waits. */
  itemId: string;
  companyId: string;
  body: CreateTaskRequest;
  /** Opens the task, for a reader who may not take it back. */
  onOpen: (taskId: string) => void;
  onAdded?: (task: Activity) => void;
  /** The task is archived again. */
  onUndone?: () => void;
}>;

type AddedTask = Readonly<{ task: Activity; press: AddAsTask }>;

const ADD_AS_TASK = ["add-as-task"] as const;

/** Whether this reader may file a task on the company; not before `/me` says so. */
export function useMayAddTaskTo(
  company: Readonly<{ writable?: boolean }>,
): boolean {
  const gate = useActivityGate("company", writableTarget(company));
  return !gate.pending && gate.refusalKey === undefined;
}

/**
 * Makes a task from a suggestion or a change on a company page. The toast
 * takes it back, and says why a write was refused.
 */
export function useAddAsTask() {
  const t = useT();
  const toast = useToast();
  const seatUndo = useSeatUndo();
  const client = useQueryClient();
  const refused = (said: string, error: Error) =>
    toast.show(`${said} ${problemMessageOf(error, t)}`, {
      tone: "danger",
      sticky: true,
    });
  const refresh = ({ task, press }: AddedTask) =>
    refetchAfterWrite(client, listsShowing(task, press), task.id);

  const undo = useMutation({
    mutationFn: async ({ task }: AddedTask) => {
      unwrap(
        await api.DELETE("/activities/{id}", {
          params: {
            path: { id: task.id },
            ...ifMatch(requireVersion(task.version)),
          },
        }),
        t,
      );
    },
    onSuccess: (_archived, added) => {
      added.press.onUndone?.();
      return refresh(added);
    },
    onError: (error) => refused(t("tasks.addUndoFailed"), error),
  });

  const add = useMutation({
    mutationKey: ADD_AS_TASK,
    mutationFn: async ({ body }: AddAsTask) => {
      const answer = await api.POST("/tasks", { body });
      // A 200 is a task that was there before the press, so it is not this
      // press's to archive.
      return {
        task: unwrap(answer, t),
        made: answer.response.status === 201,
      };
    },
    // The refresh is returned, so the row waits until the lists show the task.
    onSuccess: ({ task, made }, press) => {
      toast.show(t("tasks.added"), {
        action:
          made && task.archivable
            ? seatUndo(t("common.undo"), () => undo.mutate({ task, press }))
            : {
                kind: "open",
                label: t("create.addedOpen"),
                onAct: () => press.onOpen(task.id),
              },
      });
      press.onAdded?.(task);
      return refresh({ task, press });
    },
    onError: (error) => refused(t("tasks.addFailed"), error),
  });

  const pressed = useMutationState({
    filters: { mutationKey: ADD_AS_TASK, status: "pending" },
    select: ({ state }) => itemOf(state.variables),
  });
  return {
    add: (press: AddAsTask) => add.mutate(press),
    isAdding: (itemId: string) => pressed.includes(itemId),
  };
}

function listsShowing(task: Activity, { companyId, body }: AddAsTask) {
  const links = task.links ?? body.links ?? [];
  const keys: QueryKey[] = [
    ...taskWriteKeys("company", companyId),
    ...links.flatMap((link) => taskWriteKeys(link.entity_type, link.entity_id)),
    ["account-scan", companyId],
    worklistKey,
  ];
  // A key named twice would cancel its own refetch and send it again.
  return [...new Map(keys.map((key) => [hashKey(key), key])).values()];
}

function itemOf(variables: unknown): unknown {
  return typeof variables === "object" &&
    variables !== null &&
    "itemId" in variables
    ? variables.itemId
    : undefined;
}
