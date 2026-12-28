// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { HomeLeadRow } from "../features/brief/homeleadrow";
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

/** One lead row, waiting for its first reply unless said otherwise. */
export function leadRow(
  id: string,
  over: Partial<HomeLeadRow> = {},
): HomeLeadRow {
  return {
    id,
    version: 1,
    name: `Lead ${id}`,
    company: `Company ${id}`,
    state: "reply_due",
    rank: 0,
    unassigned: false,
    new_since_brief: false,
    arrived_at: "2026-08-24T08:00:00Z",
    score: 70,
    source: { channel: "webform", origin: null },
    reply: { sla_deadline_at: "2026-08-31T07:30:00Z", state: "within_target" },
    channels: { email: true, call: true },
    action: { kind: "email" },
    ...over,
  };
}

/** A day with its lead rows, counts and the folded line made to agree. */
export function withLeads(
  day: HomeDeals,
  rows: HomeLeadRow[],
  folded?: HomeDeals["leads"]["folded"],
): HomeDeals {
  return {
    ...day,
    leads: { rows, folded },
    counts: {
      ...day.counts,
      leads_need_you: rows.length,
      work_through: day.counts.work_through + rows.length,
    },
  };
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
      leads_need_you: 0,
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
    leads: { rows: [] },
    other_work: otherWork,
    meetings: [],
    sections: {
      deals: LOADED,
      leads: LOADED,
      other_work: LOADED,
      meetings: LOADED,
    },
    system: { visible: true, issues: [], state: LOADED },
    ...over,
  };
}

export { taskRow };
