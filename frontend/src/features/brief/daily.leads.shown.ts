// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { HomeDeals } from "../../lib/homedeals";
import { isLeadNotice, nonBuyer } from "../../lib/leadassessment";
import { reviewCopy } from "../../lib/reviewcopy";
import type { Currency } from "./home.model";
import type { HomeLeadRow } from "./homeleadrow";

/** How many lead cards the front page shows. */
const LEADS_ON_FRONT = 3;

export type Fold = NonNullable<HomeDeals["leads"]["folded"]>;

export type Prospects = NonNullable<HomeDeals["leads"]["prospects"]>;

function quietCards(
  folded: Fold | undefined,
  prospects: Prospects,
  full: boolean,
  quiet: boolean,
) {
  const entries = folded?.entries ?? [];
  const seen = new Set(entries.map((row) => row.id));
  const history = prospects.filter(
    (row) => !seen.has(row.id) && reviewCopy(row.assessment_reason),
  );
  const ordered = [...entries, ...history];
  if (full) return ordered;
  if (!quiet) return [];
  const candidates = ordered.filter(
    (row) => salesCandidate(row) && !isLeadNotice(row),
  );
  const priority = candidates.filter(
    (lead) =>
      lead.next_attempt ||
      lead.preview_basis ||
      reviewCopy(lead.assessment_reason),
  );
  // Keep bare imports in Leads. A score can fill a quiet day, but a
  // name alone gives the seller no reason to start a conversation.
  const rest = candidates.filter(
    (lead) =>
      !priority.includes(lead) &&
      (lead.lead_engagement === "commercial" ||
        lead.score_hidden ||
        lead.score > 0 ||
        lead.shared_email_at),
  );
  return [...priority, ...rest].slice(0, LEADS_ON_FRONT);
}

function salesCandidate(
  row: HomeLeadRow | Prospects[number] | NonNullable<Fold["entries"]>[number],
) {
  return (
    !nonBuyer(row) &&
    (!row.lead_engagement ||
      row.lead_engagement === "commercial" ||
      row.lead_engagement === "uncertain")
  );
}

function frontLeads(rows: readonly HomeLeadRow[]) {
  // Keep assigned work even when the inquiry itself is outside sales.
  return rows
    .filter((row) => row.unassigned || row.next_attempt || salesCandidate(row))
    .slice(0, LEADS_ON_FRONT);
}

export function leadCards(
  data: HomeDeals | undefined,
  rows: readonly HomeLeadRow[],
  full: boolean,
  currency: Currency,
) {
  const shown = full ? rows : frontLeads(rows);
  const folded = data?.leads.folded;
  const dormant = data?.leads.dormant_count ?? 0;
  const quiet =
    !shown.length && currency !== "failed" && currency !== "loading";
  const waiting = data?.leads.waiting;
  const none = !(
    folded ||
    dormant ||
    waiting?.length ||
    data?.leads.prospects?.length
  );
  const prospects = data?.leads.prospects ?? [];
  const cards = quietCards(folded, prospects, full, quiet);
  const outsideOnly =
    currency === "current" && rows.length > 0 && !shown.length;
  const showActive =
    !outsideOnly && (currency !== "confirmed_empty" || !cards.length);
  return {
    shown,
    folded,
    waiting,
    none,
    prospects,
    cards,
    outsideOnly,
    showActive,
  };
}
