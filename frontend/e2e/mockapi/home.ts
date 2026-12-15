// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../src/api/schema";
import { callTasksWorklist } from "./calls";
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
    counts_for_today: ["act_now", "suggested", "review"].includes(state),
    ...more,
  } as HomeDealRow;
}

const party = { id: "p-ruth", name: "Ruth Keller" };
const contact: NonNullable<HomeDealRow["contact"]> = {
  id: "p-ruth",
  name: "Ruth Keller",
  has_phone: true,
  has_email: true,
  call: allowed,
  email: allowed,
  missing: [],
};

type HomeLeadRow = components["schemas"]["HomeLeadRow"];

const leads: HomeLeadRow[] = [
  {
    id: "00000000-0000-4000-8000-0000000000a1",
    version: 3,
    name: "Jonas Keller",
    company: "Keller Logistik",
    state: "reply_due",
    rank: 0,
    unassigned: true,
    new_since_brief: true,
    score: 84,
    source: { channel: "webform", origin: null },
    reply: { sla_deadline_at: "2026-07-05T05:30:00Z", state: "breached" },
    channels: { email: true, call: true },
    action: { kind: "email" },
  },
  {
    id: "00000000-0000-4000-8000-0000000000a2",
    version: 1,
    name: "Priya Nair",
    company: null,
    state: "reply_due",
    rank: 1,
    unassigned: false,
    new_since_brief: false,
    score: 52,
    source: { channel: "capture", origin: null },
    reply: { sla_deadline_at: "2026-07-05T06:40:00Z", state: "within_target" },
    channels: { email: true, call: false },
    action: { kind: "email" },
  },
];

/** The lead record behind a Home lead row, as the lead's Focus card reads it. */
export const homeLeadRecord = (row: HomeLeadRow) => ({
  id: row.id,
  workspace_id: "w",
  full_name: row.name,
  company_name: row.company,
  status: "new" as const,
  score: row.score,
  owner_id: row.unassigned ? null : "u1",
  writable: true,
  captured_by: "human:u1",
  source: row.source.channel,
  version: row.version,
  created_at: "2026-07-04T16:00:00Z",
  updated_at: "2026-07-04T16:00:00Z",
});

export const homeLeadRecords = leads.map(homeLeadRecord);

const deals: HomeDealRow[] = [
  deal("d1", "Pilot rollout", "Northwind Energy", "act_now", 1, {
    sentence: {
      text: "Asked for the revised terms before the board meets on Thursday.",
      ...made,
    },
    source: { kind: "request", party, at: "2026-07-05T07:12:00Z" },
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
    source: { kind: "exchange", party, at: "2026-07-04T15:30:00Z" },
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

const meeting: HomeDeals["meetings"][number] = {
  id: "m-1",
  source: "meeting",
  category: "meetings",
  level: 3,
  consequence: "meeting_unprepared",
  title: "Pilot review with Northwind Energy",
  due_at: "2026-07-05T13:00:00Z",
  because: [{ kind: "due_today" }],
  actions: ["open"],
  occurred_precision: "instant",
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
    leads_need_you: leads.length,
    other_things: worklist.queue.length,
    system_issues: 0,
    work_through: 2 + 1 + leads.length + worklist.queue.length,
    new_since_brief: 1,
    by_state: { act_now: 2, suggested: 1, review: 1, scheduled: 1, waiting: 1 },
  },
  deals,
  leads: { rows: leads },
  other_work: worklist.queue,
  meetings: [meeting],
  sections: {
    deals: { state: "loaded" },
    leads: { state: "loaded" },
    other_work: { state: "loaded" },
    meetings: { state: "loaded" },
  },
  system: { visible: true, issues: [], state: { state: "loaded" } },
};

/** The same day with one task that came from a call, for the call-back specs. */
export const homeCallTasksDeals: HomeDeals = {
  ...homeDeals,
  counts: {
    ...homeDeals.counts,
    other_things: callTasksWorklist.queue.length,
    work_through: 2 + 1 + callTasksWorklist.queue.length,
  },
  other_work: callTasksWorklist.queue.map((item) => ({
    ...item,
    due_group: "today",
  })),
} as unknown as HomeDeals;

const walkDeal = (
  id: string,
  name: string,
  company: string,
  state: HomeDealRow["state"],
  rank: number,
  amountMajor: number,
  more: Partial<HomeDealRow>,
) =>
  deal(id, name, company, state, rank, {
    amount: { amount_minor: amountMajor * 100, currency: "EUR" },
    ...more,
  });

const walkContact = (id: string, name: string) =>
  ({ ...contact, id, name }) as NonNullable<HomeDealRow["contact"]>;

const walkSay = (text: string) => ({ text, ...made });

const walkDeals: HomeDealRow[] = [
  walkDeal("w1", "Nordwind pilot", "Nordwind Logistik", "act_now", 1, 184_000, {
    sentence: walkSay(
      "Mira Vogel asked for a call before 11:00. They want to sign this week.",
    ),
    source: {
      kind: "request",
      party: { id: "p-mira", name: "Mira Vogel" },
      at: "2026-12-11T07:40:00Z",
    },
    due: { at: "2026-12-11T10:00:00Z", has_time: true, owner: "buyer" },
    contact: walkContact("p-mira", "Mira Vogel"),
    action: { kind: "call", label: { verb: "Call", object: "Mira Vogel" } },
    new_since_brief: true,
  }),
  walkDeal("w2", "Kessler lenses", "Kessler Optik", "act_now", 2, 62_000, {
    sentence: walkSay(
      "Paul Kessler asked for 15 % off. 9 % keeps the margin whole.",
    ),
    source: {
      kind: "exchange",
      party: { id: "p-paul", name: "Paul Kessler" },
      at: "2026-12-10T16:22:00Z",
    },
    due: { at: "2026-12-11T22:59:00Z", has_time: false, owner: "seller" },
    contact: walkContact("p-paul", "Paul Kessler"),
    action: { kind: "email", label: { verb: "Email", object: "Paul Kessler" } },
  }),
  walkDeal("w3", "Peltier audit", "Peltier", "suggested", 3, 5_000, {
    sentence: walkSay(
      "Felix Peltier confirmed the budget on Wednesday. Yesterday he wrote that their legal team has no further comments.",
    ),
    source: {
      kind: "exchange",
      party: { id: "p-felix", name: "Felix Peltier" },
      at: "2026-12-10T15:10:00Z",
    },
    contact: walkContact("p-felix", "Felix Peltier"),
    action: { kind: "call", label: { verb: "Call", object: "Felix Peltier" } },
  }),
  walkDeal("w4", "Ostra rollout", "Ostra GmbH", "review", 4, 100_000, {
    sentence: walkSay(
      "Thursday’s meeting was filed after your morning brief. The follow-up is set for Mon 14 Dec.",
    ),
    source: { kind: "meeting", at: "2026-12-11T06:46:00Z" },
    due: { at: "2026-12-14T09:00:00Z", has_time: false, owner: "seller" },
    action: {
      kind: "open_meeting_brief",
      label: { verb: "Review meeting" },
    },
  }),
  walkDeal("w5", "Tavola kickoff", "Tavola", "scheduled", 5, 75_000, {
    sentence: walkSay("Signed on Thursday. Kickoff meeting is booked."),
    due: { at: "2026-12-17T09:00:00Z", has_time: true, owner: "seller" },
  }),
  walkDeal("w6", "Halden framework", "Halden", "waiting", 6, 96_000, {
    sentence: walkSay(
      "The new CFO asked to wait until the January budget round.",
    ),
    due: { at: "2027-01-12T09:00:00Z", has_time: false, owner: "buyer" },
  }),
  walkDeal("w7", "Castell renewal", "Castell", "waiting", 7, 140_000, {
    sentence: walkSay(
      "Ruth Castell asked for contact after Monday’s procurement meeting.",
    ),
    due: { at: "2026-12-15T09:00:00Z", has_time: false, owner: "buyer" },
  }),
];

/** The click dummy's seven deals, for the product run of the Home walk. */
export const homeWalkDeals: HomeDeals = {
  ...homeDeals,
  as_of: "2026-12-11T09:12:00Z",
  brief_generated_at: "2026-12-11T04:54:00Z",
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
    leads_need_you: 0,
    by_state: { act_now: 2, suggested: 1, review: 1, scheduled: 1, waiting: 2 },
    system_issues: 1,
    work_through: 3 + 1 + worklist.queue.length,
  },
  deals: walkDeals,
  leads: { rows: [] },
  other_work: worklist.queue.map((item) => ({
    ...item,
    due_at: "2026-12-11T15:00:00Z",
    due_has_time: true,
    due_group: "today",
  })),
  system: {
    visible: true,
    state: { state: "loaded" },
    issues: [
      {
        id: "sys-1",
        kind: "capture",
        title: "sales@northwind.example",
        occurred_at: "2026-12-11T07:00:00Z",
        occurrences: 3,
        fix: { screen: "capture_settings" },
      },
    ],
  },
};

type HomeDone = components["schemas"]["HomeDone"];

const doneDeal = (id: string, name: string): HomeDone["deals"][number] => ({
  deal_id: id,
  deal_name: name,
  version: 3,
  audit_log_ids: [`${id}-a1`],
  undoable_audit_log_ids: [`${id}-a1`],
  kinds: ["close_lost"],
  value_base_minor: 4_800_000,
  latest_at: "2026-07-05T05:30:00Z",
  receipts: [
    {
      id: `${id}-a1`,
      kind: "deal_close_lost",
      summary: `Closed "${name}" as lost`,
      headline: `Closed "${name}" as lost`,
      occurred_at: "2026-07-05T05:30:00Z",
      subject: { type: "deal", id, label: name },
      undo: { audit_log_id: `${id}-a1`, version: 3, reversed: false },
    },
  ],
  unloaded: 0,
});

/** Done for you with one changed deal and a small count of other changes. */
export const homeDone: HomeDone = {
  as_of: "2026-07-05T06:00:00Z",
  since: "2026-07-04T06:00:00Z",
  base_currency: "EUR",
  deals_total: 1,
  truncated: false,
  deals: [doneDeal("d1", "Pilot rollout")],
  maintenance: { count: 3, is_floor: false },
  sources_unavailable: [],
};

/** The other changes counted at the read's bound: the figure is a floor. */
export const homeDoneFloor: HomeDone = {
  ...homeDone,
  maintenance: { count: 200, is_floor: true },
};

/** A source did not answer, so the read says it is partial. */
export const homeDonePartial: HomeDone = {
  ...homeDone,
  sources_unavailable: [{ source: "mail", reason: "failed" }],
};

/** More deals changed than the read lists. */
export const homeDoneTruncated: HomeDone = {
  ...homeDone,
  deals_total: 7,
  truncated: true,
  deals: [doneDeal("d1", "Pilot rollout"), doneDeal("d2", "Lens supply")],
};

/**
 * The batched read behind the pipeline board's cards: one row for each deal asked
 * for. The first is Act now, the rest Waiting, so a cut by state has both to find.
 */
export function homeDealRows(ids: readonly string[]) {
  return {
    as_of: "2026-07-05T06:00:00Z",
    deals: ids.map((id, at) =>
      deal(id, id, "", at === 0 ? "act_now" : "waiting", at, {
        sentence: { text: `Row of ${id}.`, ...made },
      }),
    ),
  };
}
