// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { unwrap } from "../../lib/problem";
import { briefKey, worklistKey } from "../../lib/workkeys";

type MorningBrief = components["schemas"]["MorningBrief"];

/**
 * What a reader can do to one brief item. A union, so a snooze cannot be asked
 * for without the time it comes back, which the contract requires.
 */
export type BriefMarkRequest =
  | { itemId: string; mark: "act" | "dismiss" | "unsnooze" }
  | {
      itemId: string;
      mark: "snooze";
      snoozedUntil: string;
      snoozedIntent?: components["schemas"]["IntentTime"];
    };

/** The bodyless marks and the route each one posts to. */
const MARK_PATHS = {
  act: "/brief/items/{itemId}/act",
  dismiss: "/brief/items/{itemId}/dismiss",
  unsnooze: "/brief/items/{itemId}/unsnooze",
} as const;

/**
 * Act on, dismiss, snooze or un-snooze one item. The item id travels with the
 * press, so it cannot be older than the control that carried it.
 */
export function useBriefItemMark() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (variables: BriefMarkRequest) => {
      if (variables.mark === "snooze") {
        return unwrap(
          await api.POST("/brief/items/{itemId}/snooze", {
            params: { path: { itemId: variables.itemId } },
            body: {
              snoozed_until: variables.snoozedUntil,
              snoozed_intent: variables.snoozedIntent,
            },
          }),
        );
      }
      const path = MARK_PATHS[variables.mark];
      return unwrap(
        await api.POST(path, {
          params: { path: { itemId: variables.itemId } },
        }),
      );
    },
    onSuccess: (updated) => {
      queryClient.setQueryData<MorningBrief | null>(briefKey, (current) =>
        current
          ? {
              ...current,
              items: current.items.map((item) =>
                item.id === updated.id ? updated : item,
              ),
            }
          : current,
      );
      // An answered item leaves the Worklist's own lane, which the brief's cache
      // does not hold.
      void queryClient.invalidateQueries({ queryKey: worklistKey });
    },
  });
}
