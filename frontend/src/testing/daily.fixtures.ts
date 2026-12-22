// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { toMinorUnits } from "../format/minorunits";
import type { HomeDealRow, HomeDeals } from "../lib/homedeals";
import { meetingRow, taskRow } from "./brief.fixtures";
import { dealRow, homeDeals, leadRow, withLeads } from "./home.fixtures";

// A full morning for the Daily edition: made-up companies and contacts, with
// sentences about as long as a real morning's.

const id = (n: number) =>
  `0b5e1d2c-4a6f-4d8e-9c1b-${String(n).padStart(12, "0")}`;

const reach = {
  permitted: true,
  verdict: "allowed",
  consent_recorded: true,
} as const;

const contact = (n: number, name: string) => ({
  id: id(900 + n),
  name,
  has_phone: true,
  has_email: true,
  call: reach,
  email: reach,
  missing: [],
});

const say = (text: string, madeBy: "rule" | "model" = "model") => ({
  text,
  made_by: madeBy,
  made_at: "2026-12-16T05:00:00Z",
});

const money = (major: number) => ({
  amount_minor: toMinorUnits(major, "EUR"),
  currency: "EUR",
});

const mail = (n: number, name: string) => ({
  kind: "email" as const,
  label: { verb: "email", object: name },
  task_id: id(800 + n),
});

const proposal = dealRow(id(1), "act_now", {
  name: "Data platform review",
  company: { id: id(101), name: "Kestrel Analytics" },
  amount: money(6_000),
  rank: 1,
  sentence: say("Mara has not answered the proposal you sent last week."),
  contact: contact(1, "Mara Lindqvist"),
  action: mail(1, "Mara Lindqvist"),
  due: { at: "2026-12-13T16:00:00Z", has_time: false, owner: "seller" },
  source: {
    kind: "follow_up",
    at: "2026-12-10T09:12:00Z",
    activity_kind: "email",
  },
});

const rollout = dealRow(id(2), "act_now", {
  name: "Warehouse rollout, phase 2",
  company: { id: id(102), name: "Orchard Freight" },
  amount: money(28_000),
  rank: 2,
  reader_role: "account_owner",
  colleague: { answering: { id: id(701), name: "Tomas Brandt" } },
  sentence: say("Check with Tomas before following up with Ines."),
  due: { at: "2026-11-02T16:00:00Z", has_time: false, owner: "seller" },
  source: { kind: "task", at: "2026-10-28T10:00:00Z" },
});

const renewal = dealRow(id(3), "review", {
  name: "Support renewal, year 3",
  company: { id: id(103), name: "Halden Works" },
  amount: { amount_minor: 41_265_400, currency: "USD" },
  rank: 3,
  reader_role: "account_owner",
  colleague: { answering: { id: id(702), name: "Priya Nair" } },
  sentence: say(
    "Priya handles the reply. You follow up with Jonas on 4 January.",
  ),
  source: { kind: "exchange", at: "2026-12-15T15:30:00Z" },
});

const enablement = dealRow(id(4), "review", {
  name: "Team enablement",
  company: { id: id(104), name: "Bluefield Clinics" },
  amount: money(72_500),
  rank: 4,
  reader_role: "account_owner",
  colleague: { answering: { id: id(703), name: "Lena Vogt" } },
  sentence: say("Oskar is your contact at Bluefield."),
  source: { kind: "exchange", at: "2026-08-26T11:00:00Z" },
});

const studio = dealRow(id(5), "waiting", {
  name: "Dedicated studio team",
  company: { id: id(105), name: "Pinecrest Media" },
  amount: money(70_000),
  rank: 5,
  reader_role: "account_owner",
  colleague: { answering: { id: id(701), name: "Tomas Brandt" } },
  sentence: say("Tomas is the point of contact at Pinecrest."),
  counts_for_today: false,
});

const deals: HomeDealRow[] = [proposal, rollout, renewal, enablement, studio];

const followUp = {
  ...taskRow(id(201), "Ask Tomas whether Ines replied"),
  due_at: "2026-11-02T16:00:00Z",
  due_group: "overdue" as const,
  overdue: true,
  subject: { type: "deal" as const, id: id(2), label: "Orchard Freight" },
  system_display: {
    locale: "en" as const,
    subject: "Ask Tomas whether Ines replied",
  },
};

const callBack = {
  ...taskRow(id(202), "How did the call with Felix go?"),
  subject: { type: "company" as const, id: id(106), label: "Northlake Energy" },
  system_display: {
    locale: "en" as const,
    generated_parts: ["subject" as const],
    subject_by_system: true,
  },
};

const leads = [
  leadRow(id(301), {
    name: "Ruth Calloway",
    company: "Marlow Systems",
    score: 44,
    reply: { sla_deadline_at: "2026-12-04T09:00:00Z", state: "breached" },
    source: { channel: "webform", origin: "4 Dec" },
  }),
  leadRow(id(302), {
    name: "Kenji Arata",
    company: "Tidewater Labs",
    score: 41,
    rank: 1,
    reply: { sla_deadline_at: "2026-12-04T10:00:00Z", state: "breached" },
    source: { channel: "webform", origin: "4 Dec" },
  }),
  leadRow(id(303), {
    name: "Selma Ortiz",
    company: "Brightwell Studio",
    score: 47,
    rank: 2,
    reply: { sla_deadline_at: "2026-12-18T10:00:00Z", state: "within_target" },
    source: { channel: "webform", origin: "11 Dec" },
  }),
];

const meetings = [
  {
    ...meetingRow(id(401), true, "2026-12-16T08:00:00Z"),
    title: "Kestrel Analytics · weekly sync",
  },
  {
    ...meetingRow(id(402), false, "2026-12-16T12:00:00Z"),
    title: "Coaching · how to restart a quiet deal",
  },
  {
    ...meetingRow(id(403), false, "2026-12-16T15:30:00Z"),
    title: "Halden Works · renewal review",
  },
];

/** A full morning: a reviewed lead, four more to do, deals, leads and a milestone. */
export const dailyDay: HomeDeals = withLeads(
  homeDeals(deals, [followUp, callBack], {
    meetings,
    review: {
      coverage: "complete",
      as_of: "2026-12-18T13:28:00Z",
      first: `activity:${id(801)}`,
      decisions: [
        {
          obligation: `activity:${id(801)}`,
          action: "act",
          why: "Mara has not replied to the offer. Your follow-up was due on 13 December. Ask whether January or February works.",
        },
      ],
    },
    progress: [
      {
        event_id: id(501),
        record_type: "deal",
        record_id: id(1),
        occurred_at: "2026-12-10T14:00:00Z",
        kind: "advanced",
      },
    ],
  }),
  leads,
  { count: 5, next_due_at: "2026-12-18T09:00:00Z" },
);

/** The review also weighed three deals, so they follow the lead as Up next. */
export const dailyReviewed: HomeDeals = {
  ...dailyDay,
  review: dailyDay.review && {
    ...dailyDay.review,
    decisions: [
      ...dailyDay.review.decisions,
      ...dailyDay.deals.slice(1, 4).map((row) => ({
        obligation: `deal:${row.id}`,
        action: "act" as const,
        why: row.sentence?.text ?? row.name,
      })),
    ],
  },
};

/** The same morning with no review: the queue's own order leads. */
export const dailyUnreviewed: HomeDeals = { ...dailyDay, review: undefined };

/** A morning with nothing to do and nothing planned. */
export const dailyQuiet: HomeDeals = homeDeals([], [], {
  review: { coverage: "complete", decisions: [] },
});
