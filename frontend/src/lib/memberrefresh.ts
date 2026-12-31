// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { LICENSE_ENTITLEMENT_KEY } from "./license-posture";

/** The member list of Settings, read to its last page. */
export const MEMBERS_KEY = ["users-admin", "all"] as const;

// Returned to each onSuccess so the mutation stays pending until the new roster
// lands; settling first would redraw the replaced role from the stale cache.
export function useMemberRefresh() {
  const qc = useQueryClient();
  return () =>
    Promise.all([
      qc.invalidateQueries({ queryKey: MEMBERS_KEY }),
      qc.invalidateQueries({ queryKey: ["users"] }),
      qc.invalidateQueries({ queryKey: ["teams"] }),
      qc.invalidateQueries({ queryKey: ["me"] }),
      // Settings › Seats reads the seat count from its own endpoint.
      qc.invalidateQueries({ queryKey: ["installation-seat-usage"] }),
      qc.invalidateQueries({ queryKey: LICENSE_ENTITLEMENT_KEY }),
    ]);
}
