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

// An engaged lead has answered, so the move is the rep's.
export function leadStatusKind(status: LeadStatus): StatusKind {
  if (status === "engaged") return "attention";
  return status === "promoted" ? "done" : "neutral";
}
