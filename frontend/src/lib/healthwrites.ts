// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { QueryClient, QueryKey } from "@tanstack/react-query";
import { homeDealsKey } from "./homedeals";

/**
 * Stales what a write to an automation, a connection or a booking page can
 * change in the System list: Home's read and system health. `keys` are the
 * write's own reads.
 */
export function invalidateHealthAffecting(
  client: QueryClient,
  ...keys: readonly QueryKey[]
): Promise<unknown> {
  return Promise.all(
    [...keys, homeDealsKey, ["system-health"]].map((queryKey) =>
      client.invalidateQueries({ queryKey }),
    ),
  );
}
