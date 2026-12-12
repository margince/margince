import {
  hashKey,
  type InfiniteData,
  type QueryClient,
  type QueryKey,
} from "@tanstack/react-query";
import type { components } from "../api/schema";
import { taskDueOnDay } from "../format/calendarday";
import { showsAMessage, TASK_QUEUE_KEY } from "../lib/activitykeys";
import { ENTITY_KINDS } from "../lib/entity";
import { withoutRows } from "../lib/homerows";
import { problemCodeOf } from "../lib/problem";
import { recordWriteKeys } from "../lib/recordwritekeys";
import { isHandledRead, worklistKey } from "../lib/workkeys";
import { homeDayOptions } from "../lib/worklistday";

// The task's own reads are refreshed too, always. A modal open on it would
// otherwise show the old due date and verbs that no longer apply. Its written
// explanation may name the due day that just moved.
export function refetchAfterWrite(
  queryClient: QueryClient,
  invalidateKeys: readonly QueryKey[],
  taskId: string,
) {
  return Promise.all(
    [...invalidateKeys, ...taskOwnKeys(taskId)].map((queryKey) =>
      queryClient.invalidateQueries({ queryKey }),
    ),
  );
}

/**
 * After a task's Done write. The Home day was already told by hideHomeRows,
 * which reads it again once. Every other cached Worklist page loses the task's
 * row in place; only a Worklist screen on show reads again, so its counts stay
 * true. "Done for you" is not read again: the reader's own Done is not in it.
 * Every other key the control names is refreshed as after any write.
 */
export function refetchAfterDone(
  queryClient: QueryClient,
  invalidateKeys: readonly QueryKey[],
  taskId: string,
) {
  const worklistPrefix = (key: QueryKey) =>
    key.length === 1 && key[0] === worklistKey[0];
  const rest = refetchAfterWrite(
    queryClient,
    invalidateKeys.filter((key) => !worklistPrefix(key)),
    taskId,
  );
  if (!invalidateKeys.some(worklistPrefix)) return rest;
  const drop = withoutRows([{ source: "task", id: taskId }]);
  queryClient.setQueriesData<InfiniteData<Worklist>>(
    { queryKey: worklistKey },
    (day) =>
      day && Array.isArray(day.pages)
        ? { ...day, pages: day.pages.map(drop) }
        : day,
  );
  const homeHash = hashKey(homeDayOptions().queryKey);
  return Promise.all([
    rest,
    queryClient.invalidateQueries({
      queryKey: worklistKey,
      predicate: (query) =>
        query.queryHash !== homeHash && !isHandledRead(query.queryKey),
    }),
  ]);
}

const taskOwnKeys = (taskId: string): QueryKey[] => [
  ["activity", taskId],
  ["task-explanation", taskId],
];

type Activity = components["schemas"]["Activity"];
type Worklist = components["schemas"]["Worklist"];
type WorklistItem = components["schemas"]["WorklistItem"];

export async function refreshMovedTask(
  client: QueryClient,
  invalidateKeys: readonly QueryKey[],
  activity: Activity,
  companyZone: string,
) {
  const queryKey = ["activity", activity.id];
  await Promise.all([
    client.cancelQueries({ queryKey }),
    client.cancelQueries({ queryKey: worklistKey }),
  ]);
  client.setQueryData(queryKey, activity);
  const overdue = activity.due_at
    ? Date.parse(
        taskDueOnDay(
          activity.due_at,
          activity.due_has_time,
          activity.due_intent,
          companyZone,
        ),
      ) < Date.now()
    : false;
  const moved = (item: WorklistItem): WorklistItem =>
    item.source === "task" && item.id === activity.id
      ? {
          ...item,
          due_at: activity.due_at ?? undefined,
          due_has_time: activity.due_has_time,
          due_intent: activity.due_intent,
          version: activity.version,
          overdue,
          because: overdue
            ? item.because
            : item.because.filter((reason) => reason.kind !== "overdue"),
        }
      : item;
  client.setQueriesData<InfiniteData<Worklist>>(
    {
      predicate: (query) =>
        query.queryKey[0] === "worklist" && query.queryKey.length >= 4,
    },
    (day) =>
      day && Array.isArray(day.pages)
        ? {
            ...day,
            pages: day.pages.map((page) => ({
              ...page,
              queue: page.queue.map(moved),
              focus: page.focus
                ? { ...page.focus, items: page.focus.items.map(moved) }
                : page.focus,
            })),
          }
        : day,
  );
  await Promise.all([
    ...taskOwnKeys(activity.id).map((key) =>
      client.invalidateQueries({ queryKey: key }),
    ),
    ...invalidateKeys.map((key) => {
      const refresh = client.invalidateQueries({ queryKey: key });
      // Home rebuilds the whole day; record lists must land their new versions first.
      return key[0] === worklistKey[0] ? undefined : refresh;
    }),
  ]);
}

// What a refused Done says. A stale press means the task moved on under it,
// which is not the same as it not being completed.
export function completeFailureKey(
  error: unknown,
): "worklist.verb.completeStale" | "worklist.verb.completeFailed" {
  return problemCodeOf(error) === "version_skew"
    ? "worklist.verb.completeStale"
    : "worklist.verb.completeFailed";
}

export function refetchAfterAssignment(
  client: QueryClient,
  taskId: string,
  activity: components["schemas"]["Activity"] | undefined,
) {
  // Conflicts carry no links, and may follow a link or audience change.
  // Derive the broader record families from the same key catalog.
  const unknownId = "\u0000unknown-record";
  const linked = activity
    ? (activity.links ?? []).flatMap((link) =>
        recordWriteKeys(link.entity_type, link.entity_id),
      )
    : ENTITY_KINDS.flatMap((kind) =>
        recordWriteKeys(kind, unknownId).map((key) => {
          const idAt = key.indexOf(unknownId);
          return idAt < 0 ? key : key.slice(0, idAt);
        }),
      );
  return Promise.all([
    refetchAfterWrite(client, [worklistKey, TASK_QUEUE_KEY, ...linked], taskId),
    // A contact's employer can also show this task without being a direct link.
    client.invalidateQueries({ predicate: showsAMessage }),
  ]);
}
