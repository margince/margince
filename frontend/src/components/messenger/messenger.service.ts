// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { unwrap } from "../../lib/problem";

export function useMessengerService() {
  return useQuery({
    queryKey: ["messenger-service"],
    queryFn: async () => unwrap(await api.GET("/messenger/service")),
    retry: false,
    staleTime: 15000,
  });
}

/** The chosen service or, with no choice made, the only one connected. The
 *  server admits a connection on the same terms, so two left unchosen name none. */
export function messengerServiceInUse(
  service: components["schemas"]["MessengerService"] | undefined,
) {
  if (service?.active_provider) return service.active_provider;
  return service?.providers.length === 1 ? service.providers[0] : undefined;
}
