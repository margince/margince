/**
 * What kind of communication the composer is about to send, worked out from
 * what it already knows.
 *
 * Its own file beside compose.tsx because it is the one piece of this screen
 * that is a RULE rather than a rendering: the same question the server asks,
 * answered here only to decide what the reader is shown. The server remains the
 * authority and re-asks at staging.
 *
 * The rule it mirrors: a reply to a message the subject sent us is a reply,
 * whether or not anybody says so. The engine derives that from the anchor, so
 * the honest thing for a reply is to CLAIM NOTHING and let it — a claim the
 * evidence does not carry is recorded as a claim the evidence does not carry,
 * which is worse than silence. What is left to ask about is a message with no
 * anchor to derive from, which is the only case a human has to answer.
 */

import type { components } from "../api/schema";
import type { SelectOption } from "../design-system/select";
import type { Translator } from "../i18n";
import type { MessageKey } from "../i18n/en";

export type CommunicationContext =
  components["schemas"]["CommunicationContext"];

/** The anchor a composed message is answering, as far as the composer knows. */
export interface Anchor {
  kind?: string;
  direction?: string | null;
}

/**
 * Whether the message being composed continues something the subject started.
 *
 * INBOUND is the whole test. An anchor we sent ourselves is not the subject
 * writing to us, so replying to our own outbound message on a thread they never
 * answered is an unprompted follow-up wearing a reply's clothes — and it is the
 * case a rep reaches by re-opening their own sent mail.
 */
export function repliesToTheSubject(anchor: Anchor | undefined): boolean {
  if (!anchor) {
    return false;
  }
  const correspondence = anchor.kind === "email" || anchor.kind === "message";
  return correspondence && anchor.direction === "inbound";
}

/**
 * What the composer should say this message is, or nothing when nobody said.
 *
 * A reply sends a reason too once one was picked or drafted. Where the thread
 * shows a reply, the server lets any reason but marketing yield to it. So the
 * claim cannot cost a reply the thread already allows.
 */
export function contextFor(args: {
  anchor: Anchor | undefined;
  chosen: CommunicationContext | "";
}): CommunicationContext | undefined {
  return args.chosen === "" ? undefined : args.chosen;
}

/**
 * Whether the composer has to ask the reader why they are writing.
 *
 * Only where nothing else answers it. A reply usually derives its reason from
 * the thread, so it asks only when the check could not (needsReason). A
 * question with an obvious answer trains readers to answer without reading.
 * While the answered message is still read (anchorPending), nobody knows
 * whether it gives a reason, so only needsReason asks.
 */
export function asksWhy(
  anchor: Anchor | undefined,
  needsReason = false,
  anchorPending = false,
): boolean {
  return needsReason || (!anchorPending && !repliesToTheSubject(anchor));
}

// The categories a rep may claim, in the order a first message is usually
// about. The unset entry is a real OPTION rather than the select's placeholder:
// a placeholder is only a face for an unset value, and a rep who picked one has
// to be able to come back to none before sending.
//
// The five subject-serving categories are absent, and not by omission — the
// contract's enum excludes them, because a caller who could claim one could
// dress marketing as a security warning and reach somebody who has objected.
// They are the installation's own controller mail and nothing a rep composes.
export function contextOptions(t: Translator): SelectOption[] {
  return [
    { value: "", label: "—" },
    { value: "requested_followup", label: t("compose.why.requestedFollowup") },
    { value: "active_deal_followup", label: t("compose.why.activeDeal") },
    { value: "precontract_quote", label: t("compose.why.quote") },
    { value: "customer_service", label: t("compose.why.service") },
    { value: "invoice_or_payment", label: t("compose.why.invoice") },
    { value: "contract_notice", label: t("compose.why.contract") },
    { value: "account_notice", label: t("compose.why.account") },
    { value: "marketing", label: t("compose.why.marketing") },
  ];
}

/**
 * The five answers the composer offers. Each stands for a family of categories
 * the engine settles from the record. A rep never has to tell an invoice
 * notice from an account notice. "We met in person" sends as a requested
 * follow-up, with the meeting recorded first.
 */
export type ComposeReason =
  | "in_person"
  | "requested_followup"
  | "active_deal_followup"
  | "customer_service"
  | "marketing";

const REASONS: readonly Readonly<{
  value: ComposeReason;
  label: MessageKey;
  hint: MessageKey;
}>[] = [
  {
    value: "in_person",
    label: "compose.why.met",
    hint: "compose.whyHint.met",
  },
  {
    value: "requested_followup",
    label: "compose.why.asked",
    hint: "compose.whyHint.asked",
  },
  {
    value: "active_deal_followup",
    label: "compose.why.openDeal",
    hint: "compose.whyHint.openDeal",
  },
  {
    value: "customer_service",
    label: "compose.why.customer",
    hint: "compose.whyHint.customer",
  },
  {
    value: "marketing",
    label: "compose.why.marketing",
    hint: "compose.whyHint.marketing",
  },
];

/** The answers on offer. "We met in person" needs a record to note it on. */
export function reasonOptions(
  t: Translator,
  canRecordMeeting: boolean,
): SelectOption[] {
  return REASONS.filter(
    (reason) => canRecordMeeting || reason.value !== "in_person",
  ).map((reason) => ({ value: reason.value, label: t(reason.label) }));
}

/** What the chosen answer does to the message, in one line. */
export function reasonHint(reason: ComposeReason): MessageKey {
  const found = REASONS.find((entry) => entry.value === reason);
  return found ? found.hint : "compose.whyHint.asked";
}

/**
 * The answer a stored category reads as. A draft saved under an older, finer
 * category shows the family it belongs to.
 */
export function reasonOf(
  context: CommunicationContext | "",
  metInPerson: boolean,
): ComposeReason | "" {
  if (metInPerson) return "in_person";
  switch (context) {
    case "":
      return "";
    case "precontract_quote":
      return "requested_followup";
    case "invoice_or_payment":
    case "contract_notice":
    case "account_notice":
      return "customer_service";
    case "requested_followup":
    case "active_deal_followup":
    case "customer_service":
    case "marketing":
      return context;
    default:
      return "";
  }
}

/** The category an answer claims. "We met in person" claims a follow-up. */
export function contextOfReason(reason: ComposeReason): CommunicationContext {
  return reason === "in_person" ? "requested_followup" : reason;
}

export function communicationContextLabel(
  category: string | undefined,
  t: Translator,
): string | undefined {
  const option = contextOptions(t).find((entry) => entry.value === category);
  if (option) return option.label;
  const derived: Readonly<Record<string, MessageKey>> = {
    reply_to_inbound: "approval.preview.contextReply",
    security_notice: "approval.preview.contextSecurity",
    privacy_notice: "approval.preview.contextPrivacy",
    record_confirmation: "approval.preview.contextRecord",
    consent_confirmation: "approval.preview.contextConsent",
    optout_confirmation: "approval.preview.contextOptout",
  };
  const key = category ? derived[category] : undefined;
  return key ? t(key) : undefined;
}
