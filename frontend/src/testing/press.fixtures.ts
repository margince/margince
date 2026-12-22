// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import type { Receipt } from "../lib/handled";
import type { HomeDeals } from "../lib/homedeals";
import type { HomeDone } from "../lib/homedone";
import { decisionRow, taskRow } from "./brief.fixtures";
import { customerPayments } from "./customerpayments.fixtures";
import { dailyReviewed } from "./daily.fixtures";
import { dealRow, leadRow, withLeads } from "./home.fixtures";
import { meeting } from "./meetingfixture";
import { automaticStageReceipt } from "./worklist.receiptreview.fixtures";

// What Home reads beside its main answer, for the printed Daily: companies and
// contacts are the made-up ones of daily.fixtures.ts.

const id = (n: number) =>
  `0b5e1d2c-4a6f-4d8e-9c1b-${String(n).padStart(12, "0")}`;

const DAY_MS = 24 * 60 * 60 * 1000;

/** The working day `steps` after `from`, at `hour`. */
function workday(from: string, steps: number, hour: number): string {
  let at = Date.parse(from);
  for (let left = steps; left > 0; ) {
    at += DAY_MS;
    // The start of a day in the reader's zone can fall on the day before in UTC.
    const weekday = new Date(at + DAY_MS / 2).getUTCDay();
    if (weekday !== 0 && weekday !== 6) left -= 1;
  }
  return new Date(at + hour * 3_600_000).toISOString();
}

/** The reader's meetings over the working days from `from` on, two of them overlapping. */
export function pressCalendar(
  from: string,
): components["schemas"]["ActivityListResponse"] {
  const booked: [day: number, hour: number, title: string][] = [
    [0, 9, "Kestrel Analytics · weekly sync"],
    [0, 14, "Halden Works · renewal review"],
    [1, 10, "Orchard Freight · site visit in Hamburg"],
    [3, 9, "Bluefield Clinics · enablement plan"],
    [3, 9.25, "Pinecrest Media · studio team"],
    [4, 13, "Northlake Energy · first call"],
    [6, 11, "Marlow Systems · product demo"],
  ];
  return {
    data: booked.map(([day, hour, title], n) =>
      meeting(id(600 + n), workday(from, day, hour), title, "booked"),
    ),
    page: { has_more: false },
    calendar: "connected",
  };
}

const change = (
  n: number,
  deal: Readonly<{ id: string; label: string }>,
  headline: string,
  patch: Partial<Receipt> = {},
): Receipt => ({
  ...automaticStageReceipt,
  id: id(700 + n),
  headline,
  summary: headline,
  occurred_at: "2026-12-16T05:40:00Z",
  subject: { type: "deal", ...deal },
  undo: { audit_log_id: id(700 + n), version: 7, reversed: false },
  ...patch,
});

const review = { id: id(1), label: "Data platform review" };
const enablement = { id: id(4), label: "Team enablement" };
const closed = { id: id(6), label: "Reporting pilot" };

const doneDeal = (
  deal: Readonly<{ id: string; label: string }>,
  value: number,
  receipts: Receipt[],
): HomeDone["deals"][number] => ({
  deal_id: deal.id,
  deal_name: deal.label,
  version: 7,
  value_base_minor: value,
  audit_log_ids: receipts.map((receipt) => receipt.id),
  kinds: ["stage_move"],
  latest_at: "2026-12-16T05:40:00Z",
  receipts,
  unloaded: 0,
});

/** Changes to two deals Margince still lists, and one on a deal outside them. */
export const pressDone: HomeDone = {
  as_of: "2026-12-16T06:00:00Z",
  since: "2026-12-15T06:00:00Z",
  base_currency: "EUR",
  deals_total: 2,
  truncated: false,
  deals: [
    doneDeal(enablement, 7_250_000, [
      change(
        1,
        enablement,
        'Moved "Team enablement" from Proposal to Negotiation. Probability now 60%',
        {
          reason:
            "Procurement asked for contract terms and named a signing date.",
        },
      ),
    ]),
    doneDeal(review, 600_000, [
      change(2, review, 'Changed the amount on "Data platform review"', {
        kind: "deal_amount",
        reason: "The latest quote names a higher total.",
        customer_quote: "Please add the second workshop to the offer.",
      }),
      change(3, review, 'Moved "Data platform review" to Proposal', {
        reason: "Mara confirmed the scope on the call.",
        occurred_at: "2026-12-15T14:10:00Z",
      }),
    ]),
  ],
  other_deal_changes: [
    change(4, closed, 'Closed "Reporting pilot" as lost', {
      reason: "The buyer cancelled the project after the budget was withdrawn.",
    }),
  ],
  maintenance: { count: 0, is_floor: false },
  sources_unavailable: [],
};

/** Overdue money at two customers, one invoice of it more than a year old. */
export const pressPayments = customerPayments({
  company_count: 2,
  invoice_count: 3,
  totals: [{ currency: "EUR", amount_minor: 2_560_000 }],
  customers: [
    {
      company_id: id(102),
      company_name: "Orchard Freight",
      currency: "EUR",
      amount_minor: 1_840_000,
      invoice_count: 2,
      oldest_days: 24,
    },
    {
      company_id: id(104),
      company_name: "Bluefield Clinics",
      currency: "EUR",
      amount_minor: 720_000,
      invoice_count: 1,
      oldest_days: 402,
    },
  ],
  long_overdue_days: 365,
  long_overdue: {
    invoice_count: 1,
    totals: [{ currency: "EUR", amount_minor: 720_000 }],
    customers: [],
  },
});

const many = (n: number) => Array.from({ length: n }, (_, at) => at);

/** A morning whose every list runs past one page column. */
export const pressLongDay: HomeDeals = withLeads(
  {
    ...dailyReviewed,
    deals: [
      ...dailyReviewed.deals,
      ...many(32).map((n) =>
        dealRow(id(1000 + n), n % 3 ? "waiting" : "act_now", {
          name: `Rollout wave ${n + 1}, data migration and training`,
          company: { id: id(1500 + n), name: `Client company ${n + 1}` },
          sentence: {
            text: "The last two mails went unanswered. Ask for a new date.",
            made_by: "model",
            made_at: dailyReviewed.as_of,
          },
          rank: 10 + n,
          reader_role: n % 2 ? "account_owner" : "deal_owner",
        }),
      ),
    ],
    other_work: [
      ...dailyReviewed.other_work,
      ...many(9).map((n) =>
        taskRow(id(1100 + n), `Send the workshop notes to group ${n + 1}`),
      ),
      ...many(3).map((n) => decisionRow(id(1200 + n), true)),
    ],
  },
  many(14).map((n) =>
    leadRow(id(1300 + n), {
      name: `Contact ${n + 1}`,
      company: `Prospect company ${n + 1}`,
      rank: n,
      score: 40 + n,
    }),
  ),
  { count: 5, next_due_at: "2026-12-18T09:00:00Z" },
);
