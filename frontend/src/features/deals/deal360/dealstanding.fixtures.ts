// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// One deal read as drifting, for the stories of its Focus card and Details.
// It owes a reply, has one seat on it, and a stage history the ladder dates.

import type { components } from "../../../api/schema";
import { jsonResponse } from "../../../testing/story-utils";
import type { DealStandingHead } from "./dealhowitstands";
import type { DealStandingInputs } from "./dealstanding";

type Deal = components["schemas"]["Deal"];
type Stage = components["schemas"]["Stage"];
type Activity = components["schemas"]["Activity"];

export const DEAL_ID = "01a03000-0000-7000-8000-000000000001";
export const MAIL = "01a03000-0000-7000-8000-0000000000aa";
export const AS_OF = "2026-08-13T09:00:00Z";

const STAGE_NAMES = [
  "Potential deal",
  "Qualification",
  "Solution discovery",
  "Conversion strategy",
  "Proposal sent",
  "Negotiation",
  "Contract review",
];

export const STAGES: Stage[] = [
  ...STAGE_NAMES.map(
    (name, index): Stage => ({
      id: `s${index + 1}`,
      pipeline_id: "pl",
      name,
      position: index + 1,
      semantic: "open",
      win_probability: 10 + index * 10,
    }),
  ),
  {
    id: "won",
    pipeline_id: "pl",
    name: "Closed won",
    position: 8,
    semantic: "won",
    win_probability: 100,
  },
  {
    id: "lost",
    pipeline_id: "pl",
    name: "Closed lost",
    position: 9,
    semantic: "lost",
    win_probability: 0,
  },
];

export const DEAL: Deal = {
  id: DEAL_ID,
  name: "Fleet retrofit",
  amount_minor: 4_800_000,
  currency: "EUR",
  pipeline_id: "pl",
  stage_id: "s3",
  status: "open",
  writable: true,
  stalled: false,
  last_activity_at: "2026-08-01T10:00:00Z",
  expected_close_date: "2026-09-30",
  win_probability: 60,
  win_probability_source: "human",
  stage_win_probability: 40,
  source: "manual",
  captured_by: "human:u1",
  created_at: "2026-06-02T09:00:00Z",
  updated_at: "2026-08-01T10:00:00Z",
};

export function activity(
  row: Pick<Activity, "id" | "kind" | "occurred_at"> & Partial<Activity>,
): Activity {
  return {
    occurred_precision: "instant",
    offers_email: false,
    is_done: false,
    source: "manual",
    captured_by: "human:u1",
    created_at: AS_OF,
    updated_at: AS_OF,
    ...row,
  };
}

export const ACTIVITIES: Activity[] = [
  activity({
    id: "a1",
    kind: "meeting",
    meeting_status: "held",
    subject: "Kickoff call",
    occurred_at: "2026-06-03T09:00:00Z",
  }),
  activity({
    id: "a2",
    kind: "meeting",
    meeting_status: "held",
    subject: "Site visit",
    occurred_at: "2026-07-20T09:00:00Z",
  }),
  activity({
    id: MAIL,
    kind: "email",
    direction: "inbound",
    subject: "Re: retrofit timeline",
    occurred_at: "2026-08-01T10:00:00Z",
  }),
  activity({
    id: "a4",
    kind: "meeting",
    meeting_status: "booked",
    subject: "Walkthrough",
    occurred_at: "2026-08-20T09:00:00Z",
  }),
];

const ladder = { advancing: false, advanceRefused: false, onAdvance: () => {} };

export const read: DealStandingHead = {
  verdict: {
    word: "Drifting",
    tone: "warning",
    writtenBy: "deterministic",
    sentence:
      "Offer v2 has gone unanswered and the deal runs through Dana alone, 48 days before close.",
  },
  sources: { by: "model", count: 4 },
  readAt: AS_OF,
};

export function stageHistory() {
  const move = (id: string, from: string | null, to: string, at: string) => ({
    id,
    entity_type: "deal",
    entity_id: DEAL_ID,
    field: "stage_id",
    old_value: from,
    new_value: to,
    changed_at: at,
    actor_type: "human",
    actor_id: "u1",
  });
  return jsonResponse({
    data: [
      move("h3", "s2", "s3", "2026-08-07T09:00:00Z"),
      move("h2", "s1", "s2", "2026-06-18T09:00:00Z"),
      move("h1", null, "s1", "2026-06-02T09:00:00Z"),
    ],
    page: { next_cursor: null, has_more: false },
  });
}

export const drifting: DealStandingInputs = {
  deal: DEAL,
  stages: STAGES,
  asOf: AS_OF,
  activities: ACTIVITIES,
  offers: [],
  coverage: {
    withheld: false,
    pending: false,
    coverage: {
      deal_id: DEAL_ID,
      stakeholders: [
        {
          contact_id: "c1",
          contact_name: "Dana Buyer",
          role: "champion",
          engaged: true,
        },
      ],
      our_side: [],
      risks: [{ kind: "coverage_gap", summary: "No economic buyer" }],
      sections_omitted: [],
    },
  },
  card: {
    deal_id: DEAL_ID,
    story: { sentences: [] },
    reply_to: MAIL,
    generated_at: AS_OF,
    generated_by: "model",
  },
  ladder,
};
