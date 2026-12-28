import type { components } from "../../api/schema";
import { isOpenStatus, leadStatusLabel } from "../../format/leadstatus";

export { scoreFactorLabel } from "../../lib/leadscorebands";

import type { MessageKey } from "../../i18n/en";

export { isOpenStatus, LEAD_OPEN_STATUSES } from "../../format/leadstatus";

export {
  LeadBoard,
  SlaBadge,
} from "./leadpresentation.board";

export type Lead = components["schemas"]["Lead"];

// The picker's ORDER, the one thing the map above does not carry: the ladder
// reads as a progression, not an alphabet. Annotated because inferring
// `MessageKey` five times over is more than the compiler will serialise.
type StatusOption = Readonly<{ value: Lead["status"]; label: MessageKey }>;

export const LEAD_STATUS_FILTER_OPTIONS: readonly StatusOption[] = (
  ["new", "contacted", "engaged", "promoted", "disqualified"] as const
).map((value) => ({ value, label: leadStatusLabel(value) }));

export function promoteEligible(lead: Lead): boolean {
  return isOpenStatus(lead.status) && Boolean(lead.email);
}
