// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { isConfirmedFact } from "../../lib/factview";

type CompanyFact = components["schemas"]["CompanyFact"];

/**
 * The fact to show for a field: a confirmed one, then the more confident. Never
 * a suspect. The onboarding digest ranks unstored facts, which carry neither mark.
 */
export function bestFact(
  facts: readonly CompanyFact[],
  field: CompanyFact["field"],
): CompanyFact | undefined {
  return facts
    .filter((fact) => fact.field === field && !fact.suspect_reason)
    .sort(
      (a, b) =>
        Number(isConfirmedFact(b)) - Number(isConfirmedFact(a)) ||
        (b.confidence ?? 0) - (a.confidence ?? 0),
    )[0];
}
