// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type {
  HomeDealState,
  HomeDeals,
  HomeSectionState,
} from "../../lib/homedeals";

/** Act now, Suggested and Review are full rows with a button. */
export function isFullRow(state: HomeDealState): boolean {
  return state === "act_now" || state === "suggested" || state === "review";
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

/** Every section answered in full, so "all clear" may be said. */
export function everySourceAnswered(sections: HomeDeals["sections"]): boolean {
  return [
    sections.deals,
    sections.leads,
    sections.other_work,
    sections.meetings,
  ].every((section) => section.state === "loaded");
}
