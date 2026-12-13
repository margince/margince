// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../src/api/schema";
import { worklist } from "./work";

type HomeDeals = components["schemas"]["HomeDeals"];
type HomeDealRow = components["schemas"]["HomeDealRow"];

const made = { made_by: "rule", made_at: "2026-07-05T05:00:00Z" } as const;

const allowed = {
  permitted: true,
  verdict: "allowed",
  consent_recorded: true,
} as const;

function deal(
  id: string,
  name: string,
  company: string,
  state: HomeDealRow["state"],
  rank: number,
  more: Partial<HomeDealRow>,
): HomeDealRow {
  return {
    id,
    name,
    company: { id: `${id}-co`, name: company },
    stage_label: "Proposal",
    amount: { amount_minor: 4_800_000, currency: "EUR" },
    state,
    rank,
    reader_role: "deal_owner",
    sentence: { text: "", ...made },
    source: { kind: "none" },
    more_requests: 0,
    more_requests_at_least: false,
    mail_coverage_partial: false,
    new_since_brief: false,
    counts_for_today: state === "act_now" || state === "review",
    ...more,
  } as HomeDealRow;
}

const person = { id: "p-ruth", name: "Ruth Keller" };
const contact: NonNullable<HomeDealRow["contact"]> = {
  id: "p-ruth",
  name: "Ruth Keller",
  has_phone: true,
  has_email: true,
  call: allowed,
  email: allowed,
  missing: [],
};

const deals: HomeDealRow[] = [
  deal("d1", "Pilot rollout", "Northwind Energy", "act_now", 1, {
    sentence: {
      text: "Asked for the revised terms before the board meets on Thursday.",
      ...made,
    },
    source: { kind: "request", person, at: "2026-07-05T07:12:00Z" },
    due: { at: "2026-07-05T09:00:00Z", has_time: true, owner: "buyer" },
    contact,
    action: { kind: "call", label: { verb: "Call", object: "Ruth Keller" } },
    new_since_brief: true,
  }),
  deal("d2", "Lens supply", "Kessler Optics", "act_now", 2, {
    amount: undefined,
    amount_masked: true,
    sentence: {
      text: "Waiting on your answer about the delivery date.",
      ...made,
    },
    source: { kind: "exchange", person, at: "2026-07-04T15:30:00Z" },
    due: { at: "2026-07-05T14:00:00Z", has_time: true, owner: "seller" },
    contact: {
      ...contact,
      call: { permitted: false, verdict: "blocked", consent_recorded: false },
      email: { permitted: false, verdict: "blocked", consent_recorded: false },
    },
  }),
  deal("d3", "Quarterly audit", "Peltier & Sons", "review", 3, {
    sentence: {
      text: "The offer needs your sign-off before it goes out.",
      ...made,
    },
    source: { kind: "review" },
    action: {
      kind: "open_task",
      label: { verb: "Review" },
      task_id: "t-review",
    },
  }),
  deal("d4", "Site rollout", "Ostra Logistik", "suggested", 4, {
    sentence: {
      text: "Opened the proposal three times since Monday.",
      ...made,
    },
    source: { kind: "readiness" },
    contact,
    action: { kind: "call", label: { verb: "Call", object: "Ruth Keller" } },
  }),
  deal("d5", "Kickoff", "Tavola", "scheduled", 5, {
    sentence: { text: "Kickoff is booked for Thursday.", ...made },
    due: { at: "2026-07-09T09:00:00Z", has_time: true, owner: "seller" },
  }),
  deal("d6", "Framework agreement", "Halden Works", "waiting", 6, {
    sentence: { text: "Legal has the draft; nothing for you yet.", ...made },
    due: { at: "2026-07-13T09:00:00Z", has_time: false, owner: "margince" },
  }),
];

const meeting = {
  id: "m-1",
  source: "meeting",
  category: "meetings",
  level: 3,
  consequence: "meeting_unprepared",
  title: "Pilot review with Northwind Energy",
  due_at: "2026-07-05T13:00:00Z",
  because: [{ kind: "due_today" }],
  actions: ["open"],
};

/** Home's one read: the dummy's day in the product's own shape. */
export const homeDeals: HomeDeals = {
  as_of: "2026-07-05T06:00:00Z",
  brief_generated_at: "2026-07-05T05:00:00Z",
  header: {
    open_deals: deals.length,
    amount_total_minor: 4_800_000 * 5,
    currency: "EUR",
    masked_amounts_left_out: true,
    unpriced_deals: 1,
  },
  counts: {
    deals_need_you: 2,
    suggested: 1,
    open_deals: deals.length,
    other_things: worklist.queue.length,
    system_issues: 0,
    work_through: 2 + 1 + worklist.queue.length,
    new_since_brief: 1,
    by_state: { act_now: 2, suggested: 1, review: 1, scheduled: 1, waiting: 1 },
  },
  deals,
  other_work: worklist.queue,
  meetings: [meeting],
  sections: {
    deals: { state: "loaded" },
    other_work: { state: "loaded" },
    meetings: { state: "loaded" },
  },
} as unknown as HomeDeals;

const walkDeal = (
  id: string,
  name: string,
  state: HomeDealRow["state"],
  rank: number,
  amountMajor: number,
  more: Partial<HomeDealRow>,
) =>
  deal(id, name, `${name} Co`, state, rank, {
    amount: { amount_minor: amountMajor * 100, currency: "EUR" },
    sentence: { text: `${name} needs a decision.`, ...made },
    ...more,
  });

const walkCall = {
  contact,
  action: {
    kind: "call",
    label: { verb: "Call", object: "Ruth Keller" },
  },
} as Partial<HomeDealRow>;

const walkDeals: HomeDealRow[] = [
  walkDeal("w1", "Nordwind pilot", "act_now", 1, 240_000, walkCall),
  walkDeal("w2", "Kessler lenses", "act_now", 2, 118_000, walkCall),
  walkDeal("w3", "Ostra rollout", "suggested", 3, 96_000, walkCall),
  walkDeal("w4", "Peltier audit", "review", 4, 74_000, {
    action: {
      kind: "open_task",
      label: { verb: "Review" },
      task_id: "t-review",
    },
  }),
  walkDeal("w5", "Tavola kickoff", "scheduled", 5, 60_000, {
    due: { at: "2026-07-09T09:00:00Z", has_time: true, owner: "seller" },
  }),
  walkDeal("w6", "Halden framework", "waiting", 6, 44_000, {}),
  walkDeal("w7", "Castell renewal", "waiting", 7, 30_000, {}),
];

/** The click dummy's seven deals, for the product run of the Home walk. */
export const homeWalkDeals: HomeDeals = {
  ...homeDeals,
  header: {
    open_deals: 7,
    amount_total_minor: 66_200_000,
    currency: "EUR",
    masked_amounts_left_out: false,
    unpriced_deals: 0,
  },
  counts: {
    ...homeDeals.counts,
    deals_need_you: 3,
    suggested: 1,
    open_deals: 7,
    by_state: { act_now: 2, suggested: 1, review: 1, scheduled: 1, waiting: 2 },
    work_through: 3 + 1 + worklist.queue.length,
  },
  deals: walkDeals,
} as unknown as HomeDeals;
