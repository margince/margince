// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { MessageKey } from "../../i18n/en";
import { useCan } from "../../lib/capability";
import { useMagic } from "../../lib/magic.queries";
import { usePendingMarginceChanges } from "../../lib/marginchanges";
import { useMorningBrief } from "./brief.queries";

// The reads Home's morning is drawn from, beside the day itself.

// The deal reads never start for a reader without `deal.read`, so their
// sections are not drawn and nothing waits for them.
export function useDealReads() {
  const readsDeals = useCan("deal", "read");
  const brief = useMorningBrief(readsDeals);
  const magic = useMagic(readsDeals);
  const pendingChanges = usePendingMarginceChanges(readsDeals);
  return {
    readsDeals,
    brief,
    magic,
    pendingChanges,
    dealReads: readsDeals ? [brief, magic] : [],
    // No run yet answers 404, which the read turns into null.
    firstDay: readsDeals && brief.isSuccess && brief.data === null,
  };
}

/** What the waiting lanes are counted since: no last brief exists before the first. */
export function waitingHeading(firstDay: boolean): MessageKey {
  return firstDay ? "magic.heading.firstBrief" : "magic.heading.brief";
}
