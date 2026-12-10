// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";

// What the Overview cards under the Focus card list, read off the 360 alone.

type Company360 = components["schemas"]["Company360"];
type NextStep = NonNullable<Company360["next_steps"]>["data"][number];
type Contact = NonNullable<Company360["contacts"]>["data"][number];

// Each card is a glance; its link opens the tab that holds the whole list.
export const OVERVIEW_ROWS = 3;
export const OVERVIEW_CONTACTS = 2;

/** The open tasks the Focus card's step does not already name. */
export function otherOpenTasks(
  view: Company360,
  shownTaskId: string | undefined,
): NextStep[] {
  return (view.next_steps?.data ?? [])
    .filter((step) => step.activity_id !== shownTaskId)
    .slice(0, OVERVIEW_ROWS);
}

/** The contacts the relationship is strongest with, strongest first. */
export function strongestContacts(view: Company360): Contact[] {
  return [...(view.contacts?.data ?? [])]
    .sort((a, b) => b.strength.score - a.strength.score)
    .slice(0, OVERVIEW_CONTACTS);
}

/**
 * Whether the account has an open deal and nobody on file holds its economic
 * buyer seat. A roster the reader cannot see in full answers nothing.
 */
export function economicBuyerMissing(view: Company360): boolean {
  const roster = view.contacts;
  if (!roster || roster.page.has_more) {
    return false;
  }
  const open = (view.deals?.data ?? []).some((deal) => deal.status === "open");
  return (
    open &&
    !roster.data.some((contact) =>
      contact.deal_roles.some((seat) => seat.role === "economic_buyer"),
    )
  );
}
