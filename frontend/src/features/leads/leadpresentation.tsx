import type { components } from "../../api/schema";
import { leadStatusLabel } from "../../format/leadstatus";
import type { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { isOpenStatus } from "./leadpresentation.board";

export {
  isOpenStatus,
  LEAD_OPEN_STATUSES,
  LeadBoard,
  LeadScore,
  SlaBadge,
  scoreTone,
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

// The message key for one §3 factor name, falling back to the raw name for
// a factor the catalog does not know yet.
export function scoreFactorLabel(
  factor: string,
  t: ReturnType<typeof useT>,
): string {
  const key = `lead.factor.${factor}` as MessageKey;
  const label = t(key);
  return label === key ? factor : label;
}
