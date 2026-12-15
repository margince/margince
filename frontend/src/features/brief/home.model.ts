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

export type DealFilter = HomeDealState | "all";

/** Deals in the server's order, narrowed to one state or all of them. */
export function dealsIn(
  deals: readonly HomeDealRow[],
  filter: DealFilter,
): HomeDealRow[] {
  return [...deals]
    .sort((a, b) => a.rank - b.rank)
    .filter((deal) => filter === "all" || deal.state === filter);
}

export function stateCounts(
  deals: readonly HomeDealRow[],
): Record<HomeDealState, number> {
  const counts: Record<string, number> = {};
  for (const state of DEAL_STATES) counts[state] = 0;
  for (const deal of deals) counts[deal.state] = (counts[deal.state] ?? 0) + 1;
  return counts as Record<HomeDealState, number>;
}

/** From this many deals the bar shows one segment per state, not per deal. */
export const BAR_PER_STATE_FROM = 40;

export type BarSegment = Readonly<{
  key: string;
  state: HomeDealState;
  weight: number;
}>;

/**
 * The segments of the bar. One per deal, sized by amount, up to
 * BAR_PER_STATE_FROM deals, then one per state sized by its count. A deal
 * whose amount is masked takes the mean of the visible ones, so it is
 * drawn and never counted as nothing.
 * Rows carry no base-currency amount, so mixed currencies weigh each deal alike.
 */
export function barSegments(deals: readonly HomeDealRow[]): BarSegment[] {
  const ordered = dealsIn(deals, "all");
  const byState = DEAL_STATES.flatMap((state) =>
    ordered.filter((deal) => deal.state === state),
  );
  if (byState.length >= BAR_PER_STATE_FROM) {
    const counts = stateCounts(byState);
    return DEAL_STATES.filter((state) => counts[state] > 0).map((state) => ({
      key: state,
      state,
      weight: counts[state],
    }));
  }
  const priced = byState.filter(
    (deal) => !deal.amount_masked && (deal.amount?.amount_minor ?? 0) > 0,
  );
  if (new Set(priced.map((deal) => deal.amount?.currency)).size > 1) {
    return byState.map((deal) => ({
      key: deal.id,
      state: deal.state,
      weight: 1,
    }));
  }
  const seen = priced.map((deal) => deal.amount?.amount_minor ?? 0);
  const mean = seen.length
    ? seen.reduce((sum, amount) => sum + amount, 0) / seen.length
    : 1;
  return byState.map((deal) => ({
    key: deal.id,
    state: deal.state,
    weight: deal.amount_masked
      ? mean
      : Math.max(deal.amount?.amount_minor ?? 0, 1),
  }));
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
