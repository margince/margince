import type { components } from "../api/schema";
import type { StatusKind } from "../design-system/statusbadge";
import type { MessageKey } from "../i18n/en";
import { labelFor } from "../lib/labelfor";

type LeadStatus = components["schemas"]["Lead"]["status"];

export const LEAD_STATUS_LABEL: Record<LeadStatus, MessageKey> = {
  new: "lead.statusNew",
  contacted: "lead.statusContacted",
  engaged: "lead.statusEngaged",
  promoted: "lead.statusPromoted",
  disqualified: "lead.statusDisqualified",
};

/** A lead's status in words; a status this build does not know gets the neutral label. */
export function leadStatusLabel(status: LeadStatus): MessageKey {
  return labelFor(LEAD_STATUS_LABEL, status);
}

export type LeadStatusLook = Readonly<{ kind: StatusKind; dot: boolean }>;

// An engaged lead has answered, so the move is the rep's: the dot a status that
// waits on the reader wears. Neutral, since amber is for a missed SLA. An
// archived lead waits on nobody.
export function leadStatusLook(
  status: LeadStatus,
  archived: boolean,
): LeadStatusLook {
  if (status === "engaged" && !archived) return { kind: "neutral", dot: true };
  return { kind: status === "promoted" ? "done" : "neutral", dot: false };
}

// The open ladder, as the page's open-step predicate reads it.
export const LEAD_OPEN_STATUSES = ["new", "contacted", "engaged"] as const;

type LeadOpenStatus = (typeof LEAD_OPEN_STATUSES)[number];

export function isOpenStatus(status: LeadStatus): status is LeadOpenStatus {
  return status === "new" || status === "contacted" || status === "engaged";
}
