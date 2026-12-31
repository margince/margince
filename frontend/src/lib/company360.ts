// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { unwrap } from "./problem";

export type Company360 = components["schemas"]["Company360"];

/**
 * The whole company page in one read. `enabled` holds it: the server refuses
 * the 360 of an archived company, and an empty id is a 422.
 */
export function useCompany360(id: string, enabled = true) {
  return useQuery<Company360>({
    queryKey: ["company360", id],
    enabled: enabled && id !== "",
    queryFn: async ({ signal }) => {
      return unwrap(
        await api.GET("/companies/{id}/360", {
          signal,
          params: { path: { id } },
        }),
      );
    },
  });
}

/**
 * Names for the records a company's 360 carries. Any other record answers
 * undefined, so the caller falls back to its kind.
 */
export function recordNamesIn(view?: Company360) {
  const names = new Map<string, string>();
  for (const contact of view?.contacts?.data ?? []) {
    names.set(`contact:${contact.contact_id}`, contact.full_name);
  }
  for (const deal of view?.deals?.data ?? []) {
    names.set(`deal:${deal.deal_id}`, deal.name);
  }
  const company = view?.company;
  if (company) {
    names.set(`company:${company.id}`, company.display_name);
  }
  return (entityType: string, entityId: string) =>
    names.get(`${entityType}:${entityId}`);
}
