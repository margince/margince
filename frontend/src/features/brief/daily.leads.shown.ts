// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { HomeDeals } from "../../lib/homedeals";
import { nonBuyer } from "../../lib/leadassessment";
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
  const ordered =
    folded?.entries ?? prospects.filter((p) => reviewCopy(p.assessment_reason));
  if (full) return ordered;
  if (!quiet) return [];
  const candidates = ordered.filter(salesCandidate);
  const priority = candidates.filter(
    (lead) =>
      lead.next_attempt ||
      lead.preview_basis ||
      reviewCopy(lead.assessment_reason),
  );
  if (!priority.length) {
    const history = ordered.filter(
      (lead) =>
        lead.lead_engagement === "colleague" &&
        !nonBuyer(lead) &&
        reviewCopy(lead.assessment_reason),
    );
    history.sort((a, b) =>
      (b.arrived_at ?? "").localeCompare(a.arrived_at ?? ""),
    );
    priority.push(...history.slice(0, LEADS_ON_FRONT));
  }
  const rest = candidates.filter((lead) => !priority.includes(lead));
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
