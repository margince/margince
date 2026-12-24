// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Hiding a mail thread as not relevant, and bringing it back. Both writes and
// the list of hidden threads live here. The drawer's action, its undo and the
// settings list then share one definition of what a change refreshes.

import {
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";

import { api } from "../api/client";
import type { components } from "../api/schema";
import { undoAction, useOwnToast } from "../design-system/toast";
import { useT } from "../i18n";
import { showsAMessage } from "./activitykeys";
import { problemMessageOf, unwrap } from "./problem";

export type HiddenThread = components["schemas"]["MailHideThread"];

export const HIDDEN_MAIL_KEY = ["hidden-mail"] as const;

/** Hidden threads a page at a time, the caller's own or all for an operator. */
export function useHiddenMail() {
  return useInfiniteQuery({
    queryKey: HIDDEN_MAIL_KEY,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/capture/hidden-mail", {
          params: { query: { after: pageParam } },
        }),
      ),
    getNextPageParam: (last) => last.next_after ?? undefined,
  });
}

/**
 * Hides one thread, or restores it. A change reaches every read that could be
 * drawing the thread, because the answer names threads and no record.
 */
export function useHideThread() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (variables: {
      threadKey: string;
      restore: boolean;
      reason?: string;
    }) => {
      const params = { path: { thread_key: variables.threadKey } };
      return unwrap(
        variables.restore
          ? await api.POST("/activities/threads/{thread_key}/restore", {
              params,
            })
          : await api.POST("/activities/threads/{thread_key}/hide", {
              params,
              body: variables.reason ? { reason: variables.reason } : {},
            }),
      );
    },
    onSuccess: async () => {
      void queryClient.invalidateQueries({ predicate: showsAMessage });
      // Results already drawn would keep the thread until the next search.
      for (const queryKey of [["search"], ["palette-search"]]) {
        void queryClient.invalidateQueries({ queryKey });
      }
      await queryClient.invalidateQueries({ queryKey: HIDDEN_MAIL_KEY });
    },
  });
}

/**
 * Restores one thread and reports a refusal as a toast whose Retry asks again.
 * `confirmed` is said when the thread is back.
 */
export function useRestoreThread({
  confirmed,
}: Readonly<{ confirmed?: string }> = {}) {
  const t = useT();
  const toast = useOwnToast();
  const mutation = useHideThread();
  // The caller may be gone by the time this settles, and React Query drops the
  // callbacks of an unmounted observer. The awaited promise still settles.
  const restore = async (threadKey: string) => {
    toast.withdraw();
    try {
      await mutation.mutateAsync({ threadKey, restore: true });
      if (confirmed) toast.show(confirmed);
    } catch (error) {
      toast.show(problemMessageOf(error, t), {
        tone: "danger",
        action: undoAction(t("common.retry"), () => void restore(threadKey)),
      });
    }
  };
  return {
    restore: (threadKey: string) => void restore(threadKey),
    isPending: mutation.isPending,
    isSuccess: mutation.isSuccess,
  };
}
