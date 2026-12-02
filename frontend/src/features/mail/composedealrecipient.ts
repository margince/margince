// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Whom a first message started from a deal is drafted for, and which draft
// route reaches them. A contact at the deal's company drafts on that account,
// as a company composer does. A contact who holds a seat on the deal but works
// elsewhere drafts on their own record. Either way the draft is about the deal.

import { useQueries } from "@tanstack/react-query";
import { addressKey } from "../../lib/addresskey";
import { contactQuery } from "../../lib/contact.queries";
import { useDealCoverage } from "../../lib/usedealcoverage";
import { useAccountRecipient, useAnchorProject } from "./composefiling";
import type { RelinkKind } from "./composerelink";

/** How a deal-started draft reaches its recipient. */
export type DealRoute = Readonly<{
  /** The deal's company when the recipient works there; "" drafts on the contact. */
  companyId: string;
  /** Only an open deal grounds a draft; a closed one drafts without it. */
  dealOpen: boolean;
}>;

// The seats a reader may open, by every address their contact has on file.
// A seat whose contact the reader cannot open has no name and is skipped.
function useSeatOwners(dealId: string | undefined, wanted: boolean) {
  const coverage = useDealCoverage(dealId ?? "", dealId !== undefined);
  const seats = (coverage.coverage?.stakeholders ?? []).filter(
    (seat) => seat.contact_name,
  );
  const contacts = useQueries({
    queries: seats.map((seat) => ({
      ...contactQuery(seat.contact_id),
      enabled: wanted,
    })),
  });
  const owners = new Map<string, string>();
  for (const { data: contact } of contacts) {
    if (!contact) continue;
    const addresses = [
      contact.primary_email,
      ...(contact.emails ?? []).map((address) => address.email),
    ];
    for (const address of addresses) {
      if (address) owners.set(addressKey(address), contact.id);
    }
  }
  return {
    ownerOf: (address: string) => owners.get(addressKey(address)),
    // Withheld seats are unknown, not none: the deal may still have contacts.
    none: coverage.ready && !coverage.withheld && seats.length === 0,
  };
}

/**
 * useDealRecipient is useAccountRecipient for a deal composer. The account is
 * the deal's company, and a seat on the deal also counts as a recipient.
 */
export function useDealRecipient(
  dealId: string | undefined,
  addressed: Readonly<{ to: readonly string[]; cc: readonly string[] }>,
  started: Readonly<{ contactId?: string; recordAddress?: string }>,
) {
  const deal = useAnchorProject("deal", dealId ?? "");
  const companyId = dealId === undefined ? undefined : deal.companyId;
  const account = useAccountRecipient(companyId, addressed, started);
  // A To the account resolves needs no seat read.
  const seats = useSeatOwners(
    dealId,
    !account.recipientId && addressed.to.length > 0,
  );
  const seatId = account.recipientId
    ? ""
    : (addressed.to.map(seats.ownerOf).find((owner) => owner) ?? "");
  const route: DealRoute = {
    companyId: account.recipientId ? (companyId ?? "") : "",
    dealOpen: deal.dealOpen,
  };
  return {
    ...account,
    recipientId: account.recipientId || seatId,
    route,
    // Nobody at the company and nobody seated leaves nobody to draft for.
    noContacts:
      deal.settled &&
      (companyId === undefined || account.noContacts) &&
      seats.none,
  };
}

/**
 * Whom a new message is drafted for, on the two origins that name a recipient
 * from To: a company and a deal. Every other origin, and a reply, has none.
 */
export function useDraftRecipient(
  origin: Readonly<{
    newMessage: boolean;
    entityType: RelinkKind;
    entityId: string;
  }>,
  addressed: Readonly<{ to: readonly string[]; cc: readonly string[] }>,
  started: Readonly<{ contactId?: string; recordAddress?: string }>,
) {
  const { newMessage, entityType, entityId } = origin;
  const fromDeal = newMessage && entityType === "deal";
  const fromCompany = newMessage && entityType === "company";
  const accountCompanyId = fromCompany ? entityId : undefined;
  const company = useAccountRecipient(accountCompanyId, addressed, started);
  const deal = useDealRecipient(
    fromDeal ? entityId : undefined,
    addressed,
    started,
  );
  return {
    groundable: fromDeal || fromCompany,
    accountCompanyId,
    account: fromDeal ? deal : company,
  };
}
