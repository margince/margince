// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { unwrap } from "../../lib/problem";
import { SIGN_OFF_QUERY, SIGNATURE_QUERY } from "../mail/composesignoff";

export type EmailSignature = components["schemas"]["EmailSignature"];

export function useSignature() {
  return useQuery({
    queryKey: [SIGNATURE_QUERY],
    queryFn: async () => unwrap(await api.GET("/me/email-signature")),
    // Edit waits for this read, so offline it fails at once instead of pausing.
    networkMode: "always",
    refetchOnReconnect: true,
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
      if (saved) queryClient.setQueryData([SIGNATURE_QUERY], saved);
      queryClient.invalidateQueries({ queryKey: [SIGNATURE_QUERY] });
      queryClient.invalidateQueries({ queryKey: [SIGN_OFF_QUERY] });
      onSaved();
    },
  });
}
