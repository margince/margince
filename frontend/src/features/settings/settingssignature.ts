// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { unwrap } from "../../lib/problem";
import { SIGN_OFF_QUERY } from "../mail/composesignoff";

export type EmailSignature = components["schemas"]["EmailSignature"];

const SIGNATURE_QUERY = ["me-email-signature"];

export function useSignature() {
  return useQuery({
    queryKey: SIGNATURE_QUERY,
    queryFn: async () => unwrap(await api.GET("/me/email-signature")),
  });
}

/**
 * Writes (or, empty, clears) the caller's own signature, and sends back to ask
 * everything that read it: the settings row, and every composer's preview of
 * the sign-off a send appends.
 */
export function useSaveSignature(onSaved: () => void) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (
      next: components["schemas"]["SaveEmailSignatureRequest"],
    ) => {
      return unwrap(
        await api.PUT("/me/email-signature", {
          body: next,
        }),
      );
    },
    onSuccess: (saved) => {
      // An editor opened before the refetch lands starts from this copy.
      if (saved) queryClient.setQueryData(SIGNATURE_QUERY, saved);
      queryClient.invalidateQueries({ queryKey: SIGNATURE_QUERY });
      queryClient.invalidateQueries({ queryKey: [SIGN_OFF_QUERY] });
      onSaved();
    },
  });
}
