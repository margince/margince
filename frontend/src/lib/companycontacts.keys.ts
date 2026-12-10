// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { QueryClient } from "@tanstack/react-query";
import { invalidateCompany } from "./recordwritekeys";

export function companyContactsListKey(companyId: string): string {
  return `company-contacts:${companyId}`;
}

// A contact filed under a company moves its tab count, summary, roster and
// coverage band, and its count on the companies list.
export function refreshCompanyContacts(
  client: QueryClient,
  companyId: string | undefined,
): Promise<void> {
  const companies = client.invalidateQueries({ queryKey: ["companies"] });
  if (companyId === undefined) return companies;
  return Promise.all([
    companies,
    invalidateCompany(client, { id: companyId }),
    client.invalidateQueries({ queryKey: [companyContactsListKey(companyId)] }),
    client.invalidateQueries({ queryKey: ["company-coverage", companyId] }),
  ]).then(() => undefined);
}
