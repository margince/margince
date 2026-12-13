// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { HomeDealRow, HomeDeals } from "../lib/homedeals";
import { taskRow } from "./brief.fixtures";

type WorklistItem = HomeDeals["other_work"][number];

const LOADED = { state: "loaded" } as const;

/** One deal row in a state, with only what the state needs. */
export function dealRow(
  id: string,
  state: HomeDealRow["state"],
  over: Partial<HomeDealRow> = {},
): HomeDealRow {
  return {
    id,
    name: `Deal ${id}`,
    company: { id: `co-${id}`, name: `Company ${id}` },
    stage_label: "Proposal",
    amount: { amount_minor: 1_200_000, currency: "EUR" },
    state,
    rank: 1,
    reader_role: "deal_owner",
    sentence: {
      text: `The sentence for ${id}.`,
      made_by: "rule",
      made_at: "2026-08-31T05:00:00Z",
    },
    source: { kind: "none" },
    more_requests: 0,
    more_requests_at_least: false,
    mail_coverage_partial: false,
    new_since_brief: false,
    counts_for_today: ["act_now", "suggested", "review"].includes(state),
    ...over,
  } as HomeDealRow;
}

/** Home's one read, with counts that add up to the rows given. */
export function homeDeals(
  deals: HomeDealRow[] = [],
  otherWork: WorklistItem[] = [],
  over: Partial<HomeDeals> = {},
): HomeDeals {
  const by = (state: HomeDealRow["state"]) =>
    deals.filter((row) => row.state === state).length;
  const needYou = by("act_now") + by("review");
  return {
    as_of: "2026-08-31T06:42:00Z",
    brief_generated_at: "2026-08-31T05:00:00Z",
    header: {
      open_deals: deals.length,
      amount_total_minor: deals.length * 1_200_000,
      currency: "EUR",
      masked_amounts_left_out: false,
      unpriced_deals: 0,
    },
    counts: {
      deals_need_you: needYou,
      suggested: by("suggested"),
      open_deals: deals.length,
      other_things: otherWork.length,
      system_issues: 0,
      work_through: needYou + by("suggested") + otherWork.length,
      new_since_brief: 0,
      by_state: {
        act_now: by("act_now"),
        suggested: by("suggested"),
        review: by("review"),
        scheduled: by("scheduled"),
        waiting: by("waiting"),
      },
    },
    deals,
    other_work: otherWork,
    meetings: [],
    sections: { deals: LOADED, other_work: LOADED, meetings: LOADED },
    system: { visible: true, issues: [], state: LOADED },
    ...over,
  };
}

export { taskRow };
