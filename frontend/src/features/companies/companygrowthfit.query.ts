// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { unwrap } from "../../lib/problem";

type GrowthFit = components["schemas"]["CompanyGrowthFit"];

export const growthFitKey = (companyId: string) =>
  ["company-growth-fit", companyId] as const;

/** The company's growth-fit reading, shared by the chapter and its chip. */
export function useGrowthFit(companyId: string) {
  return useQuery({
    queryKey: growthFitKey(companyId),
    queryFn: async () =>
      readable(
        unwrap(
          await api.GET("/companies/{id}/growth-fit", {
            params: { path: { id: companyId } },
          }),
        ),
      ),
  });
}

export async function reassessGrowthFit(companyId: string): Promise<GrowthFit> {
  return readable(
    unwrap(
      await api.POST("/companies/{id}/growth-fit", {
        params: { path: { id: companyId } },
      }),
    ),
  );
}

// A payload this build cannot read fails the read. Shown as "0 of 7", it would
// send the reader off to record inputs that are already there.
function readable(fit: GrowthFit): GrowthFit {
  const counts = fit.data_completeness;
  if (
    typeof fit.band !== "string" ||
    typeof counts?.present !== "number" ||
    typeof counts.expected !== "number"
  ) {
    throw new Error("the growth-fit answer has no band or no counts");
  }
  return fit;
}
