// The one place the app changes who may read a message.
//
// There are two writes because the backend has two, and they answer different
// questions. A captured message's audience is DERIVED from what every
// importing mailbox asks for, so it is changed by revising this owner's
// contribution to the thread; a hand-logged one carries an audience somebody
// set, so it is changed directly. The server says which applies — the caller
// passes the mode it was given rather than working it out from the row.
//
// Both live here because the thread write was spelled twice before: once in
// the timeline's action cluster and once in the held-threads queue, byte for
// byte, down to the sentence about what a share that changed nothing means.
// Two copies of one decision drift, and the drift shows up as a control that
// reports the wrong outcome.

import type { QueryClient, QueryKey } from "@tanstack/react-query";
import { useMutation, useQueryClient } from "@tanstack/react-query";

import { api } from "../api/client";
import type { components } from "../api/schema";
import { ifMatch, requireVersion } from "../api/version";
import { showsAMessage } from "./activitykeys";
import { unwrap } from "./problem";
import { nextDecision, recordShare } from "./threaddecisions";

type ThreadAudienceOutcome = components["schemas"]["ThreadAudienceOutcome"];
type ActivityAudience = components["schemas"]["ActivityAudience"];
type AudienceMember = components["schemas"]["AudienceMember"];

/** What a thread decision reached, for the caller that has to report it. */
export type ThreadAudienceResult = {
  threadKey: string;
  outcome: ThreadAudienceOutcome | null;
};

/**
 * useThreadAudience shares or holds back one THREAD, for a message a mailbox
 * brought in.
 *
 * The decision releases only the CALLER's hold. A thread two colleagues
 * imported opens when both allow it, so the outcome reports how many other
 * seats still hold it — a count and never a name, because whose mail a colleague
 * keeps private is itself private. A caller that does not say so renders a
 * control that looks broken when it in fact did exactly what it said.
 *
 * `invalidate` is the caller's, because what a decision invalidates depends on
 * where it was made: a timeline row refreshes its record's reads, the
 * held-threads queue refreshes the queue. The WRITE is the same either way,
 * which is why it is here and that is not.
 *
 * What every caller shares is that a decision reaches messages filed against
 * records this screen is not on — so every read that could be drawing one is
 * refreshed here rather than left to each caller to remember. Refreshing only
 * the record on screen left the same message on a colleague's contact page, or
 * on the deal it also hangs off, still saying "Everyone in the company"
 * until a reload: the change did happen, and the second page was quietly wrong
 * about it, which is the harder version to trust.
 */
export function useThreadAudience(options: {
  invalidate: (result: ThreadAudienceResult) => QueryKey[];
  onSettled?: (result: ThreadAudienceResult) => void;
}) {
  const queryClient = useQueryClient();
  return useMutation({
    // Both the thread and the decision arrive as variables, so the press
    // belongs to the render the reader saw rather than to whatever the
    // component last held (frontend/AGENTS.md, mutation-variable-coverage).
    mutationFn: async (variables: {
      threadKey: string;
      share: boolean;
      /** A deactivated colleague whose held mail the caller stands in for. */
      onBehalfOf?: string;
    }) => {
      const data = unwrap(
        await api.POST("/activities/threads/{thread_key}/audience", {
          params: { path: { thread_key: variables.threadKey } },
          body: {
            share: variables.share,
            ...(variables.onBehalfOf && { on_behalf_of: variables.onBehalfOf }),
          },
        }),
      );
      return { threadKey: variables.threadKey, outcome: data ?? null };
    },
    onMutate: nextDecision,
    onSuccess: async (result, { threadKey, share, onBehalfOf }, order) => {
      if (share) {
        recordShare(order, [
          { thread_key: threadKey, on_behalf_of: onBehalfOf },
        ]);
      }
      queryClient.invalidateQueries({ queryKey: ["system-health"] });
      queryClient.invalidateQueries({ queryKey: ["capture-health"] });
      // Every read that could be drawing one of the changed messages, not the
      // ones the answer names: the outcome names ACTIVITIES and the client is
      // never told which records they are filed against.
      await refreshMessageReads(queryClient, options.invalidate(result));
      options.onSettled?.(result);
    },
  });
}

type ThreadAudienceTarget = components["schemas"]["ThreadAudienceTarget"];
export type ThreadAudienceBatchOutcome =
  components["schemas"]["ThreadAudienceBatchOutcome"];

/** The most threads one batch decision takes, as the server bounds it. */
export const THREAD_BATCH_LIMIT = 200;

/**
 * useThreadAudiences is useThreadAudience over many threads in one request, for
 * a held backlog sorted a page at a time. Each thread is decided on the server
 * as the single write decides it, and the same reads are refreshed.
 */
export function useThreadAudiences(options: { invalidate: () => QueryKey[] }) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (variables: {
      threads: readonly ThreadAudienceTarget[];
      share: boolean;
      /** From `nextDecision`, so the caller can ask later whether it stands. */
      order: number;
    }): Promise<ThreadAudienceBatchOutcome> =>
      unwrap(
        await api.POST("/activities/threads/audience", {
          body: { share: variables.share, threads: [...variables.threads] },
        }),
      ),
    onSuccess: ({ decided }, { order, share, threads }) => {
      if (!share) return;
      const reached = new Set(decided.map((thread) => thread.thread_key));
      recordShare(
        order,
        threads.filter((target) => reached.has(target.thread_key)),
      );
    },
    onSettled: async () => {
      queryClient.invalidateQueries({ queryKey: ["system-health"] });
      queryClient.invalidateQueries({ queryKey: ["capture-health"] });
      // Settled, not succeeded: a batch stopped part-way still decided the
      // threads before the one that failed.
      await refreshMessageReads(queryClient, options.invalidate());
    },
  });
}

/** The audience write for a message somebody logged by hand. */
export type MessageAudienceVariables = {
  activityId: string;
  version: number | undefined;
  audience: ActivityAudience;
  /** The full replacement set, read only when `audience` is `selected`. */
  members?: AudienceMember[];
};

/**
 * useMessageAudience limits (or re-opens) who may read ONE message.
 *
 * Per message on purpose: a thread is not a unit of trust, and the contact
 * stays visible to everyone either way. It carries If-Match, so a row whose
 * audience somebody else changed first refuses rather than overwriting a
 * decision this reader never saw.
 */
export function useMessageAudience(options: {
  invalidate: () => QueryKey[];
  onSettled?: () => void;
}) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (variables: MessageAudienceVariables) => {
      return unwrap(
        await api.PATCH("/activities/{id}/audience", {
          params: {
            path: { id: variables.activityId },
            ...ifMatch(requireVersion(variables.version)),
          },
          body: variables.members
            ? { audience: variables.audience, members: variables.members }
            : { audience: variables.audience },
        }),
      );
    },
    onSuccess: async () => {
      // The message's own canonical read and every timeline it appears on. One
      // message is filed against several records, so the caller's screen is
      // never the whole answer — and it is not the caller's to remember either.
      await refreshMessageReads(queryClient, options.invalidate());
      options.onSettled?.();
    },
  });
}

/**
 * Re-reads what shows a message's audience, and resolves once the caller's own
 * reads hold the new answer.
 *
 * The write answers with an Activity, which cannot stand in for the read. The
 * sweep is not awaited: one offline or retrying timeline would hold the dialog.
 * It starts first, so the awaited refetch joins it rather than cancelling it.
 */
async function refreshMessageReads(
  queryClient: QueryClient,
  callerKeys: QueryKey[],
): Promise<void> {
  void queryClient.invalidateQueries({ predicate: showsAMessage });
  await Promise.all(
    callerKeys.map((queryKey) =>
      queryClient.invalidateQueries({ queryKey }, { cancelRefetch: false }),
    ),
  );
}
