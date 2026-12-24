// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A seat's standing hide rules: the list, and the writes that change it.

import {
  type QueryClient,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { useToast } from "../../design-system/toast";
import { useT } from "../../i18n";
import { unwrap } from "../../lib/problem";
import type { MutationOutcome } from "../../lib/undoableremoval";

export type HideRule = components["schemas"]["HideRule"];
export type HideRuleBody = Pick<HideRule, "scope" | "value">;

/** The most rules one seat keeps; the server refuses the next one. */
export const HIDE_RULE_MAX = 200;

const HIDE_RULES_KEY = ["hide-rules"] as const;

export function useHideRules() {
  return useQuery({
    queryKey: HIDE_RULES_KEY,
    queryFn: async () => unwrap(await api.GET("/capture/hide-rules")).data,
  });
}

/** Whether the list as last read holds as many rules as a seat may keep. */
export function hideRulesFull(queryClient: QueryClient): boolean {
  const rules = queryClient.getQueryData<HideRule[]>(HIDE_RULES_KEY);
  return (rules?.length ?? 0) >= HIDE_RULE_MAX;
}

// Without an outcome it is the dialog's add. With one it is an Undo putting a
// removed rule back, which says so in its own words.
export function useAddHideRule(outcome?: MutationOutcome<HideRuleBody>) {
  const t = useT();
  const toast = useToast();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (body: HideRuleBody) =>
      unwrap(await api.POST("/capture/hide-rules", { body })),
    onError: outcome?.onError,
    onSuccess: (rule, asked) => {
      if (outcome) {
        outcome.onSuccess(asked);
        return;
      }
      // The server answers a rule the seat already has with that same rule.
      // The toast says what holds for both.
      toast.show(t("hideRules.inPlace", { name: rule.value }));
    },
    // A refusal can mean another tab filled the list, so it reads again too.
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: HIDE_RULES_KEY }),
  });
}

export function useRemoveHideRule(
  outcome: MutationOutcome<HideRuleBody | null>,
) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (rule: HideRule): Promise<HideRuleBody> => {
      unwrap(
        await api.DELETE("/capture/hide-rules/{rule_id}", {
          params: { path: { rule_id: rule.id } },
        }),
      );
      return { scope: rule.scope, value: rule.value };
    },
    onError: outcome.onError,
    onSuccess: (removed) => outcome.onSuccess(removed),
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: HIDE_RULES_KEY }),
  });
}
