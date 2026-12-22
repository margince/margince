// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useState } from "react";
import type { ISODate } from "../../format/datepattern";
import { useCan } from "../../lib/capability";
import { useHomeDone } from "../../lib/homedone";
import { shownPayments } from "./brief.payments";
import { useCustomerPayments } from "./brief.payments.queries";
import type { PressReads } from "./daily.press.words";
import { useCalendarRange } from "./daily.week.range";

/** How long the press waits for a slow or offline read before it prints without it. */
const PATIENCE_MS = 6_000;

function usePatience(): boolean {
  const [spent, setSpent] = useState(false);
  useEffect(() => {
    const timer = setTimeout(() => setSpent(true), PATIENCE_MS);
    return () => clearTimeout(timer);
  }, []);
  return spent;
}

/**
 * The reads Home makes beside its main answer, from the queries Home mounts.
 * They are the week's meetings, the changes done for the reader and customer
 * payments. `settled` turns true once each has answered or failed. A read the
 * press gave up on prints as unread, never as empty.
 */
export function usePressReads(
  today: ISODate,
  zone: string,
): Readonly<{ settled: boolean; reads: PressReads }> {
  const range = useCalendarRange(today, zone, true);
  const readsDeals = useCan("deal", "read");
  const done = useHomeDone(readsDeals);
  const payments = useCustomerPayments(true);
  const spent = usePatience();
  const answered =
    range !== undefined &&
    (!readsDeals || !done.isPending) &&
    (!payments.allowed || !payments.query.isPending);
  return {
    settled: answered || spent,
    reads: {
      range: range ?? "failed",
      done: readsDeals
        ? { data: done.data, stale: done.isRefetchError }
        : undefined,
      payments:
        payments.allowed && payments.query.isPending
          ? "unread"
          : shownPayments(payments),
    },
  };
}
