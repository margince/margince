// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { QueryKey } from "@tanstack/react-query";
import { REPORTING_EVALUATION_KEY } from "./reportingfigures";

export function dealBillingDependants(id: string): QueryKey[] {
  return [
    ["deal-products", id],
    ["win-commercial", id],
    ["monthly-revenue"],
    REPORTING_EVALUATION_KEY,
  ];
}
