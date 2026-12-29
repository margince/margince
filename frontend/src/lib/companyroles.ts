// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { MessageKey } from "../i18n/en";

/**
 * What a company can be to a project. Partner is first because the picker
 * starts on it: a project already has its customer when another company joins.
 */
export const COMPANY_ROLES = ["partner", "subcontractor", "customer"] as const;

type CompanyRole = (typeof COMPANY_ROLES)[number];

export const COMPANY_ROLE_LABEL: Readonly<Record<CompanyRole, MessageKey>> = {
  partner: "projectRole.partner",
  subcontractor: "projectRole.subcontractor",
  customer: "projectRole.customer",
};

/** A role's words, or undefined for a role this build does not know. */
export function companyRoleLabel(role: string): MessageKey | undefined {
  const known = COMPANY_ROLES.find((value) => value === role);
  return known && COMPANY_ROLE_LABEL[known];
}
