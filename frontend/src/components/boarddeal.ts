// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The board's view model: what a deal ROW becomes on a CARD.
//
// The card takes a model rather than the wire row, so every fact it states has
// to be copied across here — a field left out is silently absent on every card
// in every column, which is the failure the tests beside this file exist for.

import type { components } from "../api/schema";
import type { BoardDealMail } from "../design-system/dealcard";
import type { BoardDeal } from "../design-system/pipelineboard";
import { dealAmountWithheld } from "../lib/dealamount";
import type { DealSignalFacts } from "../lib/dealsignal";
import { idleSince } from "../lib/idlebase";
import { routeHash } from "../lib/router";
import type { CompanyNaming } from "./companymarks";
import type { OwnerNaming } from "./entityref";

type Deal = components["schemas"]["Deal"];

/**
 * What a deal's company reads as on its card, in the four readings it has.
 *
 * Withheld carries the mask, the same control the table's company cell draws. A
 * company the screen has a name for is named. A company whose read FAILED says
 * so, because a deal that names a company the reader could not fetch is not a
 * deal with no company. Only a deal naming no company draws nothing.
 *
 * A name still in flight also draws nothing rather than a uuid: the card's
 * company line is a name a reader recognises and an id is not one. That is the
 * one case where an empty slot is a wait rather than a claim, and it resolves
 * itself.
 */
function dealCompany(
  deal: Deal,
  naming: CompanyNaming,
): Pick<
  BoardDeal,
  | "company"
  | "companyId"
  | "companyHref"
  | "companyWithheld"
  | "companyUnreadable"
> {
  if (deal.masked_fields?.includes("company_id")) {
    return { company: "", companyId: "", companyWithheld: true };
  }
  if (deal.company_id && naming.unreadable.has(deal.company_id)) {
    return { company: "", companyId: "", companyUnreadable: true };
  }
  const mark = deal.company_id ? naming.marks.get(deal.company_id) : undefined;
  return {
    company: mark?.name ?? "",
    companyId: mark?.name ? (deal.company_id ?? "") : "",
    // The company's address, built HERE because this is the tier that holds
    // routes. A deal with no company, or one whose name has not resolved,
    // gets none — the card then draws prose, which is what a slot with no
    // name has to say anyway.
    companyHref:
      deal.company_id && mark?.name
        ? routeHash({ screen: "companies", id: deal.company_id })
        : undefined,
  };
}

/**
 * What a deal's signal is read from (`lib/dealsignal`). The card holds these
 * fields and the table reads them off the row, through this one mapping.
 */
export function dealSignalFacts(deal: Deal): DealSignalFacts {
  return {
    stalled: deal.stalled ?? false,
    idleSince: idleSince(deal),
    idleSincePrecision: deal.last_activity_at
      ? deal.last_activity_precision
      : undefined,
    closeDate:
      deal.status === "open" ? (deal.expected_close_date ?? null) : null,
  };
}

export function toBoardDeal(
  deal: Deal,
  naming: CompanyNaming,
  owners?: OwnerNaming,
  ownerPhotos?: ReadonlyMap<string, string>,
): BoardDeal {
  const measuredAt = Date.now();
  const ownerName = owners?.(deal.owner_id);
  return {
    id: deal.id,
    name: deal.name,
    ...dealCompany(deal, naming),
    // Both halves as the wire sent them. Nobody has priced every deal, and a
    // card that filled in either half would state a figure this deal does not
    // have — a zero amount, or a euro sign over an unknown currency.
    valueMinor: deal.amount_minor ?? null,
    currency: deal.currency ?? null,
    valueWithheld: dealAmountWithheld(deal),
    probabilityPct:
      deal.status === "open" ? (deal.win_probability ?? null) : null,
    ...dealSignalFacts(deal),
    measuredAt,
    archived: deal.archived_at != null,
    ...(deal.status === "open"
      ? { closeDateProvisional: deal.close_date_provisional ?? false }
      : { closedAt: deal.closed_at ?? null }),
    owner:
      ownerName && deal.owner_id
        ? {
            id: deal.owner_id,
            name: ownerName,
            photo: ownerPhotos?.get(deal.owner_id),
          }
        : null,
    lastEmail: boardMail(deal.last_email, measuredAt),
    mainContact: deal.main_contact
      ? {
          name: deal.main_contact.name,
          role: deal.main_contact.role ?? null,
          others: deal.main_contact.others,
        }
      : null,
  };
}

/**
 * The wire's last email as the card states it: when, measured from now, and
 * which way. Now is read here, where every other span on the card is. A card
 * that read the clock itself would be one no test could pin. Exported for the
 * table's column, which states the same chip off the same row.
 */
export function boardMail(
  last: Deal["last_email"],
  measuredAt = Date.now(),
): BoardDealMail | null {
  if (!last) {
    return null;
  }
  return {
    at: last.occurred_at,
    precision: last.occurred_precision,
    measuredAt,
    direction: last.direction ?? null,
  };
}
