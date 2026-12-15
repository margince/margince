// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { DEAL_STATES } from "../../lib/homedealrow";
import type {
  HomeDealRow,
  HomeDealState,
  HomeDeals,
  HomeSectionState,
} from "../../lib/homedeals";

export { DEAL_STATES };

/** Act now, Suggested and Review are full rows with a button. */
export function isFullRow(state: HomeDealState): boolean {
  return state === "act_now" || state === "suggested" || state === "review";
}

/** How many deals each state holds, every state named, as the index line counts them. */
export function stateCounts(
  deals: readonly HomeDealRow[],
): Record<HomeDealState, number> {
  const counts: Record<string, number> = {};
  for (const state of DEAL_STATES) counts[state] = 0;
  for (const deal of deals) counts[deal.state] = (counts[deal.state] ?? 0) + 1;
  return counts as Record<HomeDealState, number>;
}

/** The five ways a section can be, and the sixth, a read that gave nothing. */
export type Currency =
  | "loading"
  | "current"
  | "last_checked"
  | "partial"
  | "confirmed_empty"
  | "failed";

/**
 * Which of the five displays a section is in. A refresh that failed keeps the
 * rows it had and says so (last checked). An empty section is confirmed empty
 * only when every source answered.
 */
export function currencyOf(
  section: HomeSectionState | undefined,
  rows: number,
  read: Readonly<{ pending: boolean; refreshFailed: boolean }>,
): Currency {
  if (read.pending) return "loading";
  if (!section) return "failed";
  if (section.state === "failed") return rows > 0 ? "last_checked" : "failed";
  if (read.refreshFailed) return rows > 0 ? "last_checked" : "failed";
  if (section.state === "partial") return "partial";
  if (rows === 0) {
    return section.empty_reason === "source_unreadable"
      ? "failed"
      : "confirmed_empty";
  }
  return "current";
}

/**
 * The counts of the sentence, in the order it says them, and their sum, which
 * is the number the button shows. The one sum serves both, so they cannot
 * disagree whatever the read's own total says.
 */
export function sentenceCounts(counts: HomeDeals["counts"]) {
  const parts = {
    deals: counts.deals_need_you,
    leads: counts.leads_need_you,
    others: counts.other_things,
    suggested: counts.suggested,
  };
  return {
    ...parts,
    total: parts.deals + parts.leads + parts.others + parts.suggested,
  };
}

/** Every section answered in full, so "all clear" may be said. */
export function everySourceAnswered(sections: HomeDeals["sections"]): boolean {
  return [
    sections.deals,
    sections.leads,
    sections.other_work,
    sections.meetings,
  ].every((section) => section.state === "loaded");
}
