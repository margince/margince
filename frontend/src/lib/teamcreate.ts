// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../api/client";
import { ANALYTICS_CONTEXT_KEY } from "./analyticskeys";
import { unwrap } from "./problem";

/** Creates a team and refreshes every list that names teams. */
export function useCreateTeam(onCreated?: () => void) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (name: string) =>
      unwrap(await api.POST("/teams", { body: { name } })),
    onSuccess: async () => {
      onCreated?.();
      qc.invalidateQueries({ queryKey: ANALYTICS_CONTEXT_KEY });
      await qc.invalidateQueries({ queryKey: ["teams"] });
    },
  });
}
