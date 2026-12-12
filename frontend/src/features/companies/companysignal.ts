// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  lastActivityMoment,
  type RowSignal,
  touchSignal,
} from "../../lib/rowsignal";
import type { Company } from "./companies";

/**
 * A company row's signal: the last touch, or "Quiet" once the server's
 * dormancy ladder puts the account on its dormant or stale rung. The rung is
 * the one the list's Activity filter narrows by, so the cell and the filter
 * agree for every installation's ladder.
 */
export function companySignal(
  company: Pick<
    Company,
    "last_activity_at" | "last_activity_precision" | "dormancy"
  >,
  now: number,
  zone: string,
): RowSignal | null {
  const cold = company.dormancy === "dormant" || company.dormancy === "stale";
  const signal = touchSignal(
    lastActivityMoment(company),
    now,
    zone,
    () => cold,
  );
  if (signal || !cold) {
    return signal;
  }
  return { kind: "neverTouched" };
}
