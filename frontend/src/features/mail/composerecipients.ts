// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMemo } from "react";
import type { components } from "../../api/schema";
import type {
  TokenCard,
  TokenSuggestion,
} from "../../design-system/tokeninput";
import { addressKey } from "../../lib/addresskey";
import { ENTITY } from "../../lib/entity";
import { routeHash } from "../../lib/router";

type Contact = components["schemas"]["Contact"];
type Contact360 = components["schemas"]["Contact360"];
type Company360 = components["schemas"]["Company360"];
type User = components["schemas"]["User"];
type Team = components["schemas"]["Team"];

const MAILABLE_STATUS: ReadonlySet<User["status"]> = new Set([
  "active",
  "invited",
]);

export type RecipientOffers = Readonly<{
  contacts: readonly TokenSuggestion[];
  colleagues: readonly TokenSuggestion[];
}>;

/**
 * The addresses this message can be built out of, from reads the composer already holds.
 * The label is the name a reader remembers; the address is the value and the hint.
 * Contacts: the contact, the contacts around it, then the account's roster.
 * A contact with no address is left out, because it would refuse at the send.
 */
export function recipientSuggestions({
  contact,
  related = [],
  company,
  colleagues = [],
  senderAddress,
}: Readonly<{
  contact?: Contact360;
  related?: readonly Contact[];
  company?: Company360;
  colleagues?: readonly (User | Team)[];
  /** The signed-in sender's address, never a recipient of their own mail. */
  senderAddress?: string;
}>): RecipientOffers {
  // The sender's own address stays out even where a contact holds it.
  const seen = new Set(
    senderAddress === undefined ? [] : [addressKey(senderAddress)],
  );
  const contacts: TokenSuggestion[] = [];
  const members: TokenSuggestion[] = [];
  const offerInto =
    (out: TokenSuggestion[]) =>
    (value: string | null | undefined, label: string, card?: TokenCard) => {
      const address = value?.trim();
      if (!address || seen.has(addressKey(address))) {
        return;
      }
      seen.add(addressKey(address));
      out.push({ value: address, label, hint: address, card });
    };
  const offer = offerInto(contacts);
  const account = company?.company?.display_name;
  const contactCard = (
    id: string,
    title: string | null | undefined,
    employer: string | undefined,
  ) => ({
    identity: id,
    href: routeHash(ENTITY.contact.route(id)),
    about: [title, employer].filter(Boolean).join(" · ") || undefined,
  });
  const subject = contact?.contact;
  for (const address of subject?.emails ?? []) {
    if (address.archived_at) {
      continue;
    }
    offer(
      address.email,
      subject?.full_name ?? address.email,
      subject && contactCard(subject.id, subject.title, account),
    );
  }
  for (const around of related) {
    offer(
      around.primary_email,
      around.full_name,
      contactCard(around.id, around.title, around.employer?.company_name),
    );
  }
  for (const rostered of company?.contacts?.data ?? []) {
    offer(
      rostered.primary_email,
      rostered.full_name,
      contactCard(rostered.contact_id, rostered.title, account),
    );
  }
  const offerMember = offerInto(members);
  for (const member of colleagues) {
    // An agent seat has no mailbox anyone writes to, and a suspended or
    // deactivated member no longer reads one.
    if (
      !("email" in member) ||
      member.is_agent ||
      !MAILABLE_STATUS.has(member.status)
    ) {
      continue;
    }
    offerMember(member.email, member.display_name, {
      identity: member.id,
      photo: member.avatar_url,
    });
  }
  return { contacts, colleagues: members };
}

type SuggestionReads = Parameters<typeof recipientSuggestions>[0];

/** The offers, held across renders so the address fields skip other fields' keystrokes. */
export function useRecipientSuggestions({
  contact,
  related,
  company,
  colleagues,
  senderAddress,
}: SuggestionReads): RecipientOffers {
  return useMemo(
    () =>
      recipientSuggestions({
        contact,
        related,
        company,
        colleagues,
        senderAddress,
      }),
    [contact, related, company, colleagues, senderAddress],
  );
}
