// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The exclusion rules' reads and writes, against the exclusion store.

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { useToast } from "../../design-system/toast";
import { useT } from "../../i18n";
import { throwProblem, unwrap } from "../../lib/problem";
import type { MutationOutcome } from "../../lib/undoableremoval";

type CaptureExclusion = components["schemas"]["CaptureExclusion"];
type Scope = components["schemas"]["CaptureExclusionScope"];
type Kind = components["schemas"]["CaptureExclusionKind"];

export function useExclusions() {
  return useQuery({
    queryKey: ["capture-exclusions"],
    queryFn: async () => {
      const { data, error, response } = await api.GET("/capture/exclusions");
      if (error || !response.ok) {
        throwProblem(error);
      }
      return data;
    },
  });
}

export type ExclusionBody = {
  scope: Scope;
  kind: Kind;
  value: string;
  connection_id?: string;
};

// Without an outcome it is the dialog's add. With one it is an Undo putting a
// removed rule back, which says so in its own words.
export function useAddExclusion(outcome?: MutationOutcome<ExclusionBody>) {
  const toast = useToast();
  const t = useT();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (body: ExclusionBody) => {
      return unwrap(await api.POST("/capture/exclusions", { body }));
    },
    onError: outcome?.onError,
    onSuccess: (_written, added) => {
      queryClient.invalidateQueries({ queryKey: ["capture-exclusions"] });
      if (outcome) {
        outcome.onSuccess(added);
        return;
      }
      toast.show(t("settings.addedItem", { name: added.value }));
    },
  });
}

export function useRemoveExclusion(
  outcome: MutationOutcome<ExclusionBody | null>,
) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (rule: CaptureExclusion): Promise<ExclusionBody> => {
      unwrap(
        await api.DELETE("/capture/exclusions/{id}", {
          params: { path: { id: rule.id } },
        }),
      );
      return {
        scope: rule.scope,
        kind: rule.kind,
        value: rule.value,
        connection_id: rule.connection_id ?? undefined,
      };
    },
    onError: outcome.onError,
    onSuccess: (removed) => {
      queryClient.invalidateQueries({ queryKey: ["capture-exclusions"] });
      outcome.onSuccess(removed);
    },
  });
}
