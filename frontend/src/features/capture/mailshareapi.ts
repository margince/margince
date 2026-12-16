import { useMutation, useQueryClient } from "@tanstack/react-query";

import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { emailPresentationKey } from "../../lib/activitykeys";
import { throwProblem, unwrap } from "../../lib/problem";

export type EmailHolder = components["schemas"]["EmailHolder"];

type Variables = Readonly<{ activityId: string }>;

/**
 * Ask the mailboxes holding a withheld email to share its conversation, or take
 * that ask back. Both calls name the email by its activity id, and both
 * refresh the drawer's read so the holder lines show the new state.
 */
export function useMailShareRequest() {
  const queryClient = useQueryClient();
  const refresh = (variables: Variables) =>
    queryClient.invalidateQueries({
      queryKey: emailPresentationKey(variables.activityId),
    });
  const ask = useMutation({
    mutationFn: async ({ activityId }: Variables) =>
      unwrap(
        await api.POST("/activities/{id}/mail-share-request", {
          params: { path: { id: activityId } },
          body: {},
        }),
      ),
    onSuccess: (_, variables) => refresh(variables),
  });
  const withdraw = useMutation({
    mutationFn: async ({ activityId }: Variables) => {
      const { error } = await api.DELETE(
        "/activities/{id}/mail-share-request",
        {
          params: { path: { id: activityId } },
        },
      );
      if (error) {
        throwProblem(error);
      }
    },
    onSuccess: (_, variables) => refresh(variables),
  });
  return { ask, withdraw };
}
