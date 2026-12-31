// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type QueryClient,
  queryOptions,
  useQuery,
} from "@tanstack/react-query";
import { api } from "../../api/client";
import { unwrap } from "../../lib/problem";
import { invalidateCompany } from "../../lib/recordwritekeys";

export function factsKey(companyId: string) {
  return ["company-facts", companyId] as const;
}

// The receipt drawer's read of one cited claim. A verdict makes the receipt
// stale (the badge, the verified line), so settle invalidates this key too.
export function claimEvidenceKey(companyId: string) {
  return ["claim-evidence", companyId] as const;
}

export function companyFactsQuery(companyId: string) {
  return queryOptions({
    queryKey: factsKey(companyId),
    queryFn: async () => {
      const data = unwrap(
        await api.GET("/companies/{id}/facts", {
          params: { path: { id: companyId } },
        }),
      );
      return data.data ?? [];
    },
  });
}

/** Every stored fact about one company, technical ones included. */
export function useCompanyFacts(
  companyId: string,
  { enabled = true }: Readonly<{ enabled?: boolean }> = {},
) {
  return useQuery({ ...companyFactsQuery(companyId), enabled });
}

// The keys are the ones the consumers register: React Query matches segments
// exactly, so a near-miss spelling refreshes nothing.
export async function settleFacts(
  queryClient: QueryClient,
  company: Readonly<{ id: string; is_anchor: boolean }>,
) {
  await Promise.all([
    queryClient.invalidateQueries({ queryKey: factsKey(company.id) }),
    queryClient.invalidateQueries({ queryKey: claimEvidenceKey(company.id) }),
    invalidateCompany(queryClient, company),
    queryClient.invalidateQueries({ queryKey: ["companies"] }),
  ]);
}
