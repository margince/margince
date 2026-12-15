// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";

type Deal = components["schemas"]["Deal"];

/**
 * Whether the reader may not see the deal's amount. A masked currency counts:
 * the figure stays on the wire, but without its unit it says nothing.
 */
export function dealAmountWithheld(
  deal: Readonly<Pick<Deal, "masked_fields">>,
): boolean {
  const masked = deal.masked_fields ?? [];
  return masked.includes("amount_minor") || masked.includes("currency");
}
